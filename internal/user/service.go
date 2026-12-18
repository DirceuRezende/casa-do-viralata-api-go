package user

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

type store interface {
	Save(ctx context.Context, u *User) error
	ByID(ctx context.Context, id uuid.UUID) (*User, error)
	ByEmail(ctx context.Context, email string) (*User, error)
	List(ctx context.Context, page, size int) ([]User, int, error)
}

type Service struct{ store store }

func NewService(s store) *Service { return &Service{store: s} }

func (s *Service) Get(ctx context.Context, id uuid.UUID) (*User, error) { return s.store.ByID(ctx, id) }

func (s *Service) List(ctx context.Context, page, size int) ([]User, int, error) {
	return s.store.List(ctx, page, size)
}

// Rename altera só o nome. Usuário inexistente devolve apperr.ErrNotFound.
func (s *Service) Rename(ctx context.Context, id uuid.UUID, name string) (*User, error) {
	u, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := u.Rename(name); err != nil {
		return nil, err
	}
	return u, s.store.Save(ctx, u)
}

// EnsureAdmin cria o admin de desenvolvimento se o email ainda não existir.
func (s *Service) EnsureAdmin(ctx context.Context, email, passwordHash string, now time.Time) error {
	_, err := s.store.ByEmail(ctx, email)
	if err == nil || !errors.Is(err, apperr.ErrNotFound) {
		return err
	}
	admin, err := New(email, "Admin", passwordHash, now)
	if err != nil {
		return err
	}
	admin.Grant(RoleAdmin)
	return s.store.Save(ctx, admin)
}
