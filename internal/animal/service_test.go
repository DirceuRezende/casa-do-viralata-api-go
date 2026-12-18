package animal

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

type memStore struct{ animals []*Animal }

func (m *memStore) find(match func(*Animal) bool) (*Animal, error) {
	for _, a := range m.animals {
		if match(a) {
			c := *a
			return &c, nil
		}
	}
	return nil, apperr.ErrNotFound
}

func (m *memStore) ByID(_ context.Context, id uuid.UUID) (*Animal, error) {
	return m.find(func(a *Animal) bool { return a.ID == id })
}

func (m *memStore) BySlug(_ context.Context, slug string) (*Animal, error) {
	return m.find(func(a *Animal) bool { return a.Slug == slug })
}

func (m *memStore) SlugExists(ctx context.Context, slug string) (bool, error) {
	_, err := m.BySlug(ctx, slug)
	return err == nil, nil
}

func (m *memStore) List(_ context.Context, _ Filter, _, _ int) ([]Animal, int, error) {
	var out []Animal
	for _, a := range m.animals {
		out = append(out, *a)
	}
	return out, len(out), nil
}

func (m *memStore) Save(_ context.Context, a *Animal) error {
	c := *a
	m.animals = slices.DeleteFunc(m.animals, func(x *Animal) bool { return x.ID == a.ID })
	m.animals = append(m.animals, &c)
	return nil
}

func (m *memStore) Delete(_ context.Context, id uuid.UUID) error {
	m.animals = slices.DeleteFunc(m.animals, func(x *Animal) bool { return x.ID == id })
	return nil
}

// recordingStorage gera chaves válidas sem rede e anota o que foi apagado.
type recordingStorage struct{ deleted []string }

func (r *recordingStorage) PresignPut(_ context.Context, contentType string, _ int64) (Upload, error) {
	key := "animals/" + uuid.NewString() + "." + extensions[contentType]
	return Upload{UploadURL: "http://localhost:9000/presigned-upload/" + key, ObjectKey: key, PublicURL: r.PublicURL(key), ExpiresInSeconds: 600}, nil
}

func (r *recordingStorage) PublicURL(key string) string {
	return "http://localhost:9000/casa-do-viralata/" + key
}

func (r *recordingStorage) Delete(_ context.Context, keys []string) {
	r.deleted = append(r.deleted, keys...)
}

func newTestService() (*Service, *recordingStorage) {
	storage := &recordingStorage{}
	clock := func() time.Time { return time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC) }
	return NewService(&memStore{}, storage, 5*1024*1024, clock), storage
}

func withPhotos(name string, photos ...PhotoInput) Input {
	in := sampleInput()
	in.Name = name
	in.Photos = photos
	return in
}

func presign(t *testing.T, s *Service, contentType string) Upload {
	t.Helper()
	up, err := s.PresignPhoto(context.Background(), contentType, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return up
}

func TestCreateGeneratesUniqueSlugAndResolvesStorageURL(t *testing.T) {
	s, _ := newTestService()
	up := presign(t, s, "image/jpeg")
	in := withPhotos("Paçoca", PhotoInput{ObjectKey: &up.ObjectKey, Alt: "Paçoca"})
	first, err := s.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := s.Create(context.Background(), in)
	if first.Slug != "pacoca" || second.Slug != "pacoca-2" {
		t.Fatalf("slugs = %s, %s", first.Slug, second.Slug)
	}
	if first.Photos[0].URL != up.PublicURL {
		t.Fatalf("url = %s", first.Photos[0].URL)
	}
}

func TestUpdateDeletesRemovedKeysAndDeleteCleansTheRest(t *testing.T) {
	s, storage := newTestService()
	up1, up2 := presign(t, s, "image/png"), presign(t, s, "image/webp")
	created, err := s.Create(context.Background(), withPhotos("Pipoca",
		PhotoInput{ObjectKey: &up1.ObjectKey, Alt: "Foto 1"}, PhotoInput{ObjectKey: &up2.ObjectKey, Alt: "Foto 2"}))
	if err != nil {
		t.Fatal(err)
	}
	upd := withPhotos("Pipoca Atualizada", PhotoInput{ObjectKey: &up2.ObjectKey, Alt: "Foto 2 mantida"})
	upd.Status = "reserved"
	if _, err := s.Update(context.Background(), created.ID, upd); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(storage.deleted, []string{up1.ObjectKey}) {
		t.Fatalf("apagadas no update = %v", storage.deleted)
	}
	storage.deleted = nil
	if err := s.Delete(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(storage.deleted, []string{up2.ObjectKey}) {
		t.Fatalf("apagadas no delete = %v", storage.deleted)
	}
}

func TestPresignRejectsUnsupportedTypeAndOversizedFile(t *testing.T) {
	s, _ := newTestService()
	if _, err := s.PresignPhoto(context.Background(), "application/pdf", 1000); !isInvalid(err) {
		t.Errorf("pdf: %v", err)
	}
	if _, err := s.PresignPhoto(context.Background(), "image/jpeg", 6*1024*1024); !isInvalid(err) {
		t.Errorf("6 MB: %v", err)
	}
}

func TestCreateRejectsTraversalURLAndForeignObjectKey(t *testing.T) {
	s, _ := newTestService()
	for _, p := range []PhotoInput{
		{URL: new("/images/../secret.jpg"), Alt: "x"},
		{ObjectKey: new("animals/../../etc/passwd.jpg"), Alt: "x"},
	} {
		if _, err := s.Create(context.Background(), withPhotos("Pipoca", p)); !isInvalid(err) {
			t.Errorf("%+v: esperava erro de validação, veio %v", p, err)
		}
	}
}
