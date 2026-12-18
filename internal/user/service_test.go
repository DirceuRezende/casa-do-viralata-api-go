package user

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

// memStore é um store em memória para testar o serviço sem banco.
type memStore struct{ users map[uuid.UUID]User }

func newMemStore() *memStore { return &memStore{users: map[uuid.UUID]User{}} }

func (m *memStore) Save(_ context.Context, u *User) error { m.users[u.ID] = *u; return nil }

func (m *memStore) ByID(_ context.Context, id uuid.UUID) (*User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, apperr.ErrNotFound
	}
	return &u, nil
}

func (m *memStore) ByEmail(_ context.Context, email string) (*User, error) {
	for _, u := range m.users {
		if u.Email == email {
			return &u, nil
		}
	}
	return nil, apperr.ErrNotFound
}

func (m *memStore) List(_ context.Context, page, size int) ([]User, int, error) {
	all := make([]User, 0, len(m.users))
	for _, u := range m.users {
		all = append(all, u)
	}
	slices.SortFunc(all, func(a, b User) int { return a.CreatedAt.Compare(b.CreatedAt) })
	from := min(page*size, len(all))
	return all[from:min(from+size, len(all))], len(all), nil
}

func saved(t *testing.T, s *memStore, email string, second int) *User {
	t.Helper()
	u, err := New(email, "Ana", "h", now.Add(time.Duration(second)*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	s.Save(context.Background(), u)
	return u
}

func TestListPaginated(t *testing.T) {
	s := newMemStore()
	saved(t, s, "a@x.com", 1)
	saved(t, s, "b@x.com", 2)
	saved(t, s, "c@x.com", 3)
	items, total, _ := NewService(s).List(context.Background(), 1, 2)
	if len(items) != 1 || items[0].Email != "c@x.com" || total != 3 {
		t.Fatalf("items=%v total=%d", items, total)
	}
}

func TestRenameTrims(t *testing.T) {
	s := newMemStore()
	u := saved(t, s, "a@x.com", 1)
	got, err := NewService(s).Rename(context.Background(), u.ID, "  Bia ")
	if err != nil || got.Name != "Bia" || s.users[u.ID].Name != "Bia" {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestRenameUnknownAndBlank(t *testing.T) {
	s := newMemStore()
	svc := NewService(s)
	if _, err := svc.Rename(context.Background(), uuid.New(), "Bia"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("esperava ErrNotFound, veio %v", err)
	}
	u := saved(t, s, "a@x.com", 1)
	if _, err := svc.Rename(context.Background(), u.ID, " "); !isInvalid(err) {
		t.Fatalf("esperava erro de validação, veio %v", err)
	}
}
