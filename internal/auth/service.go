package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
	"github.com/dirceurezende/casa-do-viralata-api/internal/user"
)

// ErrInvalidCredentials cobre senha errada, usuário inexistente/inativo e refresh token inválido,
// sem distinguir para não vazar detalhe.
var ErrInvalidCredentials = errors.New("credenciais inválidas")

type users interface {
	ByID(ctx context.Context, id uuid.UUID) (*user.User, error)
	ByEmail(ctx context.Context, email string) (*user.User, error)
}

type refreshStore interface {
	Save(ctx context.Context, hash string, userID uuid.UUID, expiresAt time.Time) error
	Take(ctx context.Context, hash string) (uuid.UUID, time.Time, error)
	Delete(ctx context.Context, hash string) error
}

type hasher interface {
	Hash(raw string) (string, error)
	Matches(raw, hash string) bool
}

type issuer interface {
	Issue(u *user.User, now time.Time) (string, int64, error)
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

type Service struct {
	users      users
	refresh    refreshStore
	hasher     hasher
	issuer     issuer
	refreshTTL time.Duration
	now        func() time.Time
	dummyHash  string
}

func NewService(u users, r refreshStore, h hasher, i issuer, refreshTTL time.Duration, now func() time.Time) (*Service, error) {
	dummy, err := h.Hash(uuid.NewString())
	if err != nil {
		return nil, err
	}
	return &Service{users: u, refresh: r, hasher: h, issuer: i, refreshTTL: refreshTTL, now: now, dummyHash: dummy}, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (TokenPair, error) {
	u, err := s.activeUserByEmail(ctx, email)
	if err != nil {
		return TokenPair{}, err
	}
	if u == nil {
		s.hasher.Matches(password, s.dummyHash) // sempre roda o hash: mitiga enumeração de contas por timing
		return TokenPair{}, ErrInvalidCredentials
	}
	if !s.hasher.Matches(password, u.PasswordHash) {
		return TokenPair{}, ErrInvalidCredentials
	}
	return s.issue(ctx, u)
}

// Refresh rotaciona o refresh token: cada um só vale uma vez.
func (s *Service) Refresh(ctx context.Context, token string) (TokenPair, error) {
	userID, expiresAt, err := s.refresh.Take(ctx, hashToken(token))
	if errors.Is(err, apperr.ErrNotFound) {
		return TokenPair{}, ErrInvalidCredentials
	}
	if err != nil {
		return TokenPair{}, err
	}
	if !expiresAt.After(s.now()) {
		return TokenPair{}, ErrInvalidCredentials
	}
	u, err := s.users.ByID(ctx, userID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && !u.Active) {
		return TokenPair{}, ErrInvalidCredentials
	}
	if err != nil {
		return TokenPair{}, err
	}
	return s.issue(ctx, u)
}

// Logout revoga o refresh token (idempotente).
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.refresh.Delete(ctx, hashToken(token))
}

// activeUserByEmail devolve nil (sem erro) para email malformado, inexistente ou usuário inativo.
func (s *Service) activeUserByEmail(ctx context.Context, raw string) (*user.User, error) {
	email, err := user.NormalizeEmail(raw)
	if err != nil {
		return nil, nil
	}
	u, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil || !u.Active {
		return nil, err
	}
	return u, nil
}

func (s *Service) issue(ctx context.Context, u *user.User) (TokenPair, error) {
	now := s.now()
	access, expiresIn, err := s.issuer.Issue(u, now)
	if err != nil {
		return TokenPair{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(randomBytes(32))
	if err := s.refresh.Save(ctx, hashToken(raw), u.ID, now.Add(s.refreshTTL)); err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: access, RefreshToken: raw, ExpiresIn: expiresIn}, nil
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // crypto/rand.Read nunca falha (Go 1.24+)
	return b
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
