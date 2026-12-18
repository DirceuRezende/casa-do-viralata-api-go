package animal

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

type store interface {
	ByID(ctx context.Context, id uuid.UUID) (*Animal, error)
	BySlug(ctx context.Context, slug string) (*Animal, error)
	SlugExists(ctx context.Context, slug string) (bool, error)
	List(ctx context.Context, f Filter, page, size int) ([]Animal, int, error)
	Save(ctx context.Context, a *Animal) error
	Delete(ctx context.Context, id uuid.UUID) error
}

// PhotoStorage é onde ficam os arquivos das fotos (S3Storage em produção, um fake nos testes).
type PhotoStorage interface {
	PresignPut(ctx context.Context, contentType string, size int64) (Upload, error)
	PublicURL(objectKey string) string
	Delete(ctx context.Context, keys []string)
}

type Service struct {
	store       store
	storage     PhotoStorage
	maxFileSize int64
	now         func() time.Time
}

func NewService(s store, storage PhotoStorage, maxFileSize int64, now func() time.Time) *Service {
	return &Service{store: s, storage: storage, maxFileSize: maxFileSize, now: now}
}

// Get aceita o UUID ou o slug do animal.
func (s *Service) Get(ctx context.Context, idOrSlug string) (*Animal, error) {
	needle := strings.TrimSpace(idOrSlug)
	if id, err := uuid.Parse(needle); err == nil && len(needle) == 36 {
		return s.store.ByID(ctx, id)
	}
	if needle == "" {
		return nil, apperr.ErrNotFound
	}
	return s.store.BySlug(ctx, strings.ToLower(needle))
}

// List é a listagem do backoffice: vê todos os status.
func (s *Service) List(ctx context.Context, f Filter, page, size int) ([]Animal, int, error) {
	return s.store.List(ctx, f, page, size)
}

// ListPublic mostra só animais disponíveis, seja qual for o filtro pedido.
func (s *Service) ListPublic(ctx context.Context, f Filter, page, size int) ([]Animal, int, error) {
	f.Status = Available
	return s.store.List(ctx, f, page, size)
}

func (s *Service) Featured(ctx context.Context, limit int) ([]Animal, error) {
	featured := true
	animals, _, err := s.store.List(ctx, Filter{Featured: &featured, Status: Available}, 0, limit)
	return animals, err
}

func (s *Service) Create(ctx context.Context, in Input) (*Animal, error) {
	photos, err := s.resolvePhotos(in.Photos)
	if err != nil {
		return nil, err
	}
	now := s.now()
	a := &Animal{ID: uuid.New(), CreatedAt: now}
	if err := a.apply(in, photos, now); err != nil {
		return nil, err
	}
	if a.Slug, err = s.uniqueSlug(ctx, a.Name); err != nil {
		return nil, err
	}
	return a, s.store.Save(ctx, a)
}

// Update troca os dados e apaga do storage as fotos que saíram. O slug não muda.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in Input) (*Animal, error) {
	a, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	oldKeys := a.objectKeys()
	photos, err := s.resolvePhotos(in.Photos)
	if err != nil {
		return nil, err
	}
	if err := a.apply(in, photos, s.now()); err != nil {
		return nil, err
	}
	if err := s.store.Save(ctx, a); err != nil {
		return nil, err
	}
	kept := a.objectKeys()
	removed := slices.DeleteFunc(oldKeys, func(k string) bool { return slices.Contains(kept, k) })
	if len(removed) > 0 {
		s.storage.Delete(ctx, removed)
	}
	return a, nil
}

func (s *Service) ChangeStatus(ctx context.Context, id uuid.UUID, status Status) (*Animal, error) {
	a, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	a.ChangeStatus(status, s.now())
	return a, s.store.Save(ctx, a)
}

func (s *Service) SetFeatured(ctx context.Context, id uuid.UUID, featured bool) (*Animal, error) {
	a, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := a.SetFeatured(featured, s.now()); err != nil {
		return nil, err
	}
	return a, s.store.Save(ctx, a)
}

// Delete apaga o animal e depois as fotos dele no storage.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	a, err := s.store.ByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.Delete(ctx, id); err != nil {
		return err
	}
	if keys := a.objectKeys(); len(keys) > 0 {
		s.storage.Delete(ctx, keys)
	}
	return nil
}

func (s *Service) PresignPhoto(ctx context.Context, contentType string, size int64) (Upload, error) {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if _, ok := extensions[contentType]; !ok {
		return Upload{}, apperr.Invalid("Formato de imagem não suportado. Envie JPEG, PNG ou WebP")
	}
	if size <= 0 || size > s.maxFileSize {
		return Upload{}, apperr.Invalid("Tamanho do arquivo deve estar entre 1 byte e %d MB", s.maxFileSize/(1024*1024))
	}
	return s.storage.PresignPut(ctx, contentType, size)
}

// uniqueSlug usa o slug do nome e, se já existir, tenta "-2", "-3"...
func (s *Service) uniqueSlug(ctx context.Context, name string) (string, error) {
	base := slugFromName(name)
	candidate := base
	for i := 2; ; i++ {
		exists, err := s.store.SlugExists(ctx, candidate)
		if err != nil || !exists {
			return candidate, err
		}
		candidate = base + "-" + strconv.Itoa(i)
	}
}

// resolvePhotos aceita foto enviada por presign (objectKey) ou URL externa/seed (/images/..., http(s)://).
func (s *Service) resolvePhotos(in []PhotoInput) ([]Photo, error) {
	if len(in) == 0 {
		return nil, apperr.Invalid("Adicione ao menos uma foto do animal")
	}
	photos := make([]Photo, 0, len(in))
	for _, p := range in {
		alt, err := requireText(p.Alt, "Texto alternativo da foto", 300)
		if err != nil {
			return nil, err
		}
		photo := Photo{ID: uuid.New(), Alt: alt}
		if key := strings.TrimSpace(deref(p.ObjectKey)); key != "" {
			if !objectKeyFormat.MatchString(key) {
				return nil, apperr.Invalid("objectKey da imagem inválido: %s", key)
			}
			photo.ObjectKey, photo.URL = &key, s.storage.PublicURL(key)
		} else {
			url := strings.TrimSpace(deref(p.URL))
			if !allowedURL(url) {
				return nil, apperr.Invalid("Foto deve possuir objectKey válido ou URL permitida")
			}
			if photo.URL, err = requireText(url, "URL da foto", 500); err != nil {
				return nil, err
			}
		}
		photos = append(photos, photo)
	}
	return photos, nil
}

func allowedURL(url string) bool {
	return (strings.HasPrefix(url, "/images/") && !strings.Contains(url, "..")) ||
		strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
