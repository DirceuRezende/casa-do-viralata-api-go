// Package httpx reúne o que todo handler gin precisa: ProblemDetail, mapeamento de erros,
// leitura de query params e o usuário autenticado.
package httpx

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
)

// Problem responde no formato RFC 9457 (application/problem+json), igual ao ProblemDetail do Spring.
func Problem(c *gin.Context, status int, detail string) {
	c.Header("Content-Type", "application/problem+json") // o render JSON do gin não sobrescreve um Content-Type já definido
	c.AbortWithStatusJSON(status, gin.H{
		"type":     "about:blank",
		"title":    http.StatusText(status),
		"status":   status,
		"detail":   detail,
		"instance": c.Request.URL.Path,
	})
}

// Error traduz um erro de serviço para a resposta HTTP.
func Error(c *gin.Context, err error) {
	var invalid *apperr.ValidationError
	var upstream *apperr.UpstreamError
	switch {
	case errors.As(err, &invalid):
		Problem(c, http.StatusBadRequest, invalid.Msg)
	case errors.Is(err, apperr.ErrNotFound):
		c.AbortWithStatus(http.StatusNotFound)
	case errors.As(err, &upstream):
		slog.ErrorContext(c.Request.Context(), upstream.Msg, "err", upstream.Err)
		Problem(c, http.StatusBadGateway, upstream.Msg)
	default:
		slog.ErrorContext(c.Request.Context(), "erro inesperado", "err", err, "path", c.Request.URL.Path)
		Problem(c, http.StatusInternalServerError, "Erro interno")
	}
}

// BindJSON lê o corpo JSON; em erro já responde 400 e retorna false.
func BindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		Problem(c, http.StatusBadRequest, "Corpo da requisição inválido")
		return false
	}
	return true
}

// IntQuery lê um inteiro da query com default e faixa [lo, hi]; fora disso responde 400.
func IntQuery(c *gin.Context, name string, def, lo, hi int) (int, bool) {
	raw, ok := c.GetQuery(name)
	if !ok {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		Problem(c, http.StatusBadRequest, "Parâmetro "+name+" inválido")
		return 0, false
	}
	return n, true
}

// BoolQuery lê um booleano opcional da query (nil = ausente); valor inválido responde 400.
func BoolQuery(c *gin.Context, name string) (*bool, bool) {
	raw, ok := c.GetQuery(name)
	if !ok || raw == "" {
		return nil, true
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		Problem(c, http.StatusBadRequest, "Parâmetro "+name+" inválido")
		return nil, false
	}
	return &b, true
}

// Principal é o usuário autenticado pelo access token.
type Principal struct {
	UserID string
	Roles  []string
}

func (p Principal) IsAdmin() bool { return slices.Contains(p.Roles, "ADMIN") }

const principalKey = "httpx.principal"

func SetPrincipal(c *gin.Context, p Principal) { c.Set(principalKey, p) }

// PrincipalFrom devolve o usuário autenticado, se houver.
func PrincipalFrom(c *gin.Context) (Principal, bool) {
	p, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	return p.(Principal), true
}
