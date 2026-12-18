package user

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

var now = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func isInvalid(err error) bool {
	var v *apperr.ValidationError
	return errors.As(err, &v)
}

func TestNewNormalizesAndStartsActiveAsUser(t *testing.T) {
	u, err := New("Ana@Example.com ", "  Ana  ", "{bcrypt}hash", now)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "ana@example.com" || u.Name != "Ana" || !u.Active || !u.CreatedAt.Equal(now) {
		t.Fatalf("usuário inesperado: %+v", u)
	}
	if len(u.Roles) != 1 || u.Roles[0] != RoleUser {
		t.Fatalf("roles = %v", u.Roles)
	}
	u.Grant(RoleAdmin)
	u.Grant(RoleAdmin)
	if len(u.Roles) != 2 {
		t.Fatalf("Grant duplicou papel: %v", u.Roles)
	}
}

func TestRejectsInvalidEmailsQuickly(t *testing.T) {
	for _, email := range []string{
		"not-an-email",
		"a@" + strings.Repeat("x", 320) + ".com",
		"a@" + strings.Repeat(".", 50_000) + "@", // RE2 é linear: não trava
	} {
		start := time.Now()
		if _, err := NormalizeEmail(email); !isInvalid(err) {
			t.Errorf("esperava erro de validação para %.20q, veio %v", email, err)
		}
		if time.Since(start) > 200*time.Millisecond {
			t.Errorf("validação lenta para %.20q", email)
		}
	}
}

func TestRejectsBlankName(t *testing.T) {
	if _, err := New("a@b.com", " ", "h", now); !isInvalid(err) {
		t.Fatalf("esperava erro de validação, veio %v", err)
	}
}

func TestPasswordHashNeverInJSON(t *testing.T) {
	u, _ := New("a@b.com", "Ana", "{bcrypt}segredo", now)
	b, _ := json.Marshal(u)
	if strings.Contains(string(b), "segredo") {
		t.Fatalf("hash vazou no JSON: %s", b)
	}
}
