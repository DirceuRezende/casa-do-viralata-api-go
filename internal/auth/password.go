package auth

import (
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Bcrypt grava no formato do DelegatingPasswordEncoder do Spring ("{bcrypt}$2a$10$..."),
// então hashes criados pela versão Java continuam valendo.
type Bcrypt struct{}

const bcryptPrefix = "{bcrypt}"

func (Bcrypt) Hash(raw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	return bcryptPrefix + string(h), err
}

func (Bcrypt) Matches(raw, hash string) bool {
	h, ok := strings.CutPrefix(hash, bcryptPrefix)
	return ok && bcrypt.CompareHashAndPassword([]byte(h), []byte(raw)) == nil
}
