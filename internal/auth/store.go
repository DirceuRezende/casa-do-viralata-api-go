package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

// RefreshStore guarda só o hash SHA-256 do refresh token; o valor cru existe apenas na resposta ao cliente.
type RefreshStore struct{ db *pgxpool.Pool }

func NewRefreshStore(db *pgxpool.Pool) *RefreshStore { return &RefreshStore{db: db} }

func (s *RefreshStore) Save(ctx context.Context, hash string, userID uuid.UUID, expiresAt time.Time) error {
	_, err := s.db.Exec(ctx, `INSERT INTO refresh_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash, userID, expiresAt)
	return err
}

// Take remove e devolve o token numa única instrução: dois refresh simultâneos não usam o mesmo token.
func (s *RefreshStore) Take(ctx context.Context, hash string) (uuid.UUID, time.Time, error) {
	var userID uuid.UUID
	var expiresAt time.Time
	err := s.db.QueryRow(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1 RETURNING user_id, expires_at`, hash).
		Scan(&userID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.ErrNotFound
	}
	return userID, expiresAt, err
}

func (s *RefreshStore) Delete(ctx context.Context, hash string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1`, hash)
	return err
}
