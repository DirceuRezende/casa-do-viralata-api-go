// Package user cuida do cadastro de usuários: regras, persistência e rotas /api/users.
package user

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

type Role string

const (
	RoleUser  Role = "USER"
	RoleAdmin Role = "ADMIN"
)

// User nunca expõe o hash da senha em JSON.
type User struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Roles        []Role    `json:"roles"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"createdAt"`
}

// New registra um usuário novo: ativo, com papel USER e ID gerado aqui (não no banco).
func New(email, name, passwordHash string, now time.Time) (*User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	u := &User{ID: uuid.New(), Email: email, PasswordHash: passwordHash, Roles: []Role{RoleUser}, Active: true, CreatedAt: now}
	return u, u.Rename(name)
}

func (u *User) Rename(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return apperr.Invalid("Nome é obrigatório")
	case utf8.RuneCountInString(name) > 120:
		return apperr.Invalid("Nome excede 120 caracteres")
	}
	u.Name = name
	return nil
}

func (u *User) Grant(r Role) {
	if !slices.Contains(u.Roles, r) {
		u.Roles = append(u.Roles, r)
	}
}

// RoleNames devolve os papéis como texto, no formato da claim "roles" do JWT.
func (u *User) RoleNames() []string {
	names := make([]string, len(u.Roles))
	for i, r := range u.Roles {
		names[i] = string(r)
	}
	return names
}

// Regex RE2 roda em tempo linear: sem risco de ReDoS com entrada patológica.
var emailFormat = regexp.MustCompile(`^[^@\s]+@[^@.\s]+(?:\.[^@.\s]+)+$`)

// NormalizeEmail valida e devolve o email em minúsculas, sem espaços nas pontas.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case email == "":
		return "", apperr.Invalid("Email é obrigatório")
	case len(email) > 320:
		return "", apperr.Invalid("Email excede 320 caracteres")
	case !emailFormat.MatchString(email):
		return "", apperr.Invalid("Email inválido: %s", email)
	}
	return email, nil
}
