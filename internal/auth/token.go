// Package auth faz login, refresh e logout, emite/valida o JWT e protege as rotas.
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/dirceurezende/casa-do-viralata-api/internal/user"
)

// Tokens emite e valida access tokens HS256 com as mesmas claims da versão Java (sub, iat, exp, roles),
// então um token emitido por uma versão vale na outra.
type Tokens struct {
	secret []byte
	ttl    time.Duration
}

func NewTokens(secret []byte, ttl time.Duration) *Tokens { return &Tokens{secret: secret, ttl: ttl} }

type claims struct {
	Roles []string `json:"roles"`
	jwt.RegisteredClaims
}

// Issue devolve o token e a validade em segundos.
func (t *Tokens) Issue(u *user.User, now time.Time) (string, int64, error) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Roles: u.RoleNames(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
		},
	}).SignedString(t.secret)
	return token, int64(t.ttl.Seconds()), err
}

// Parse valida assinatura e validade (60s de tolerância de relógio, como o Spring) e devolve sub e roles.
func (t *Tokens) Parse(raw string) (sub string, roles []string, err error) {
	var c claims
	_, err = jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithLeeway(time.Minute))
	if err != nil {
		return "", nil, err
	}
	if c.Subject == "" {
		return "", nil, errors.New("token sem subject")
	}
	return c.Subject, c.Roles, nil
}
