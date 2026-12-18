package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
	"github.com/dirceurezende/casa-do-viralata-api/internal/user"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

const ttl = 7 * 24 * time.Hour

type memUsers map[uuid.UUID]*user.User

func (m memUsers) ByID(_ context.Context, id uuid.UUID) (*user.User, error) {
	if u, ok := m[id]; ok {
		return u, nil
	}
	return nil, apperr.ErrNotFound
}

func (m memUsers) ByEmail(_ context.Context, email string) (*user.User, error) {
	for _, u := range m {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, apperr.ErrNotFound
}

type stored struct {
	userID    uuid.UUID
	expiresAt time.Time
}

type memRefresh map[string]stored

func (m memRefresh) Save(_ context.Context, h string, id uuid.UUID, exp time.Time) error {
	m[h] = stored{id, exp}
	return nil
}

func (m memRefresh) Take(_ context.Context, h string) (uuid.UUID, time.Time, error) {
	s, ok := m[h]
	if !ok {
		return uuid.UUID{}, time.Time{}, apperr.ErrNotFound
	}
	delete(m, h)
	return s.userID, s.expiresAt, nil
}

func (m memRefresh) Delete(_ context.Context, h string) error { delete(m, h); return nil }

// fakeHasher conta as verificações para provar que o hash roda mesmo sem usuário.
type fakeHasher struct{ matches int }

func (*fakeHasher) Hash(raw string) (string, error) { return "hashed:" + raw, nil }
func (f *fakeHasher) Matches(raw, hash string) bool {
	f.matches++
	return hash == "hashed:"+raw
}

type fakeIssuer struct{}

func (fakeIssuer) Issue(u *user.User, _ time.Time) (string, int64, error) {
	return "access-" + u.ID.String(), 900, nil
}

type fixture struct {
	users   memUsers
	refresh memRefresh
	hasher  *fakeHasher
}

func newFixture() *fixture {
	return &fixture{users: memUsers{}, refresh: memRefresh{}, hasher: &fakeHasher{}}
}

func (f *fixture) user(t *testing.T, active bool) *user.User {
	t.Helper()
	u, err := user.New("ana@x.com", "Ana", "hashed:secret123", t0)
	if err != nil {
		t.Fatal(err)
	}
	u.Active = active
	f.users[u.ID] = u
	return u
}

func (f *fixture) svc(t *testing.T, at time.Time) *Service {
	t.Helper()
	s, err := NewService(f.users, f.refresh, f.hasher, fakeIssuer{}, ttl, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var ctx = context.Background()

func TestLoginIssuesTokensAndStoresOnlyTheHash(t *testing.T) {
	f := newFixture()
	f.user(t, true)
	pair, err := f.svc(t, t0).Login(ctx, "ANA@x.com", "secret123")
	if err != nil {
		t.Fatal(err)
	}
	if pair.AccessToken[:7] != "access-" {
		t.Fatalf("access = %s", pair.AccessToken)
	}
	if _, raw := f.refresh[pair.RefreshToken]; len(f.refresh) != 1 || raw {
		t.Fatalf("store deveria ter só o hash: %v", f.refresh)
	}
}

func TestLoginFailsForWrongPasswordUnknownMalformedAndInactive(t *testing.T) {
	f := newFixture()
	f.user(t, true)
	s := f.svc(t, t0)
	for _, c := range [][2]string{{"ana@x.com", "wrong-pass"}, {"nobody@x.com", "secret123"}, {"not-an-email", "secret123"}} {
		if _, err := s.Login(ctx, c[0], c[1]); err != ErrInvalidCredentials {
			t.Errorf("%v: esperava ErrInvalidCredentials, veio %v", c, err)
		}
	}
	clear(f.users)
	f.user(t, false)
	if _, err := s.Login(ctx, "ana@x.com", "secret123"); err != ErrInvalidCredentials {
		t.Fatalf("inativo: veio %v", err)
	}
}

func TestRefreshRotatesAndOldTokenStopsWorking(t *testing.T) {
	f := newFixture()
	f.user(t, true)
	first, _ := f.svc(t, t0).Login(ctx, "ana@x.com", "secret123")
	second, err := f.svc(t, t0.Add(time.Minute)).Refresh(ctx, first.RefreshToken)
	if err != nil || second.RefreshToken == first.RefreshToken {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := f.svc(t, t0.Add(61*time.Second)).Refresh(ctx, first.RefreshToken); err != ErrInvalidCredentials {
		t.Fatalf("token antigo ainda vale: %v", err)
	}
	if _, err := f.svc(t, t0.Add(62*time.Second)).Refresh(ctx, second.RefreshToken); err != nil {
		t.Fatalf("token novo deveria valer: %v", err)
	}
}

func TestRefreshFailsWhenExpiredUnknownOrUserInactive(t *testing.T) {
	f := newFixture()
	u := f.user(t, true)
	pair, _ := f.svc(t, t0).Login(ctx, "ana@x.com", "secret123")
	if _, err := f.svc(t, t0.Add(ttl+time.Second)).Refresh(ctx, pair.RefreshToken); err != ErrInvalidCredentials {
		t.Errorf("expirado: %v", err)
	}
	if _, err := f.svc(t, t0).Refresh(ctx, "unknown"); err != ErrInvalidCredentials {
		t.Errorf("desconhecido: %v", err)
	}
	again, _ := f.svc(t, t0).Login(ctx, "ana@x.com", "secret123")
	u.Active = false
	if _, err := f.svc(t, t0).Refresh(ctx, again.RefreshToken); err != ErrInvalidCredentials {
		t.Errorf("inativo: %v", err)
	}
}

func TestLogoutRevokesAndIsIdempotent(t *testing.T) {
	f := newFixture()
	f.user(t, true)
	s := f.svc(t, t0)
	pair, _ := s.Login(ctx, "ana@x.com", "secret123")
	s.Logout(ctx, pair.RefreshToken)
	s.Logout(ctx, pair.RefreshToken)
	if _, err := s.Refresh(ctx, pair.RefreshToken); err != ErrInvalidCredentials {
		t.Fatalf("logout não revogou: %v", err)
	}
}

func TestLoginRunsPasswordCheckEvenWithoutUser(t *testing.T) {
	f := newFixture()
	inactive := f.user(t, false)
	s := f.svc(t, t0)
	before := f.hasher.matches
	s.Login(ctx, "nobody@x.com", "secret123")
	s.Login(ctx, "not-an-email", "secret123")
	s.Login(ctx, inactive.Email, "secret123")
	if got := f.hasher.matches - before; got != 3 {
		t.Fatalf("matches = %d, esperava 3", got)
	}
}

func TestBcryptUsesSpringFormat(t *testing.T) {
	h, err := Bcrypt{}.Hash("secret12345")
	if err != nil || h[:8] != "{bcrypt}" {
		t.Fatalf("hash = %q, err = %v", h, err)
	}
	if !(Bcrypt{}).Matches("secret12345", h) || (Bcrypt{}).Matches("errada", h) {
		t.Fatal("Matches incorreto")
	}
	// hash real gravado pelo Spring Security (DelegatingPasswordEncoder) para "admin12345"
	if !(Bcrypt{}).Matches("admin12345", "{bcrypt}$2a$10$NddgfSFEbLltmcrVS2nciehxbjcnxrSCIzidwqGx8UtP/APPO.Qqe") {
		t.Fatal("hash do Spring não foi aceito")
	}
}

func TestTokensRoundTripAndRejectTampered(t *testing.T) {
	tok := NewTokens([]byte("test-secret-0123456789abcdef0123456789"), 15*time.Minute)
	u, _ := user.New("a@b.com", "Ana", "h", t0)
	u.Grant(user.RoleAdmin)
	raw, exp, err := tok.Issue(u, time.Now())
	if err != nil || exp != 900 {
		t.Fatalf("issue: %v %d", err, exp)
	}
	sub, roles, err := tok.Parse(raw)
	if err != nil || sub != u.ID.String() || len(roles) != 2 {
		t.Fatalf("parse: %v %s %v", err, sub, roles)
	}
	if _, _, err := tok.Parse(raw[:len(raw)-2] + "xx"); err == nil {
		t.Fatal("token adulterado foi aceito")
	}
	old, _, _ := tok.Issue(u, time.Now().Add(-2*time.Hour))
	if _, _, err := tok.Parse(old); err == nil {
		t.Fatal("token expirado foi aceito")
	}
}
