package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/dirceurezende/casa-do-viralata-api/internal/httpx"
)

// Middleware autentica o bearer token e aplica as regras de acesso por rota (o SecurityConfig do Java).
// É global no engine para valer também em 404/405: sem token, qualquer rota protegida responde 401 primeiro.
// Regras finas (ADMIN ou dono) ficam nos handlers.
func Middleware(tokens *Tokens) gin.HandlerFunc {
	return func(c *gin.Context) {
		authenticated := false
		if raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok {
			sub, roles, err := tokens.Parse(raw)
			if err != nil {
				unauthorized(c)
				return
			}
			httpx.SetPrincipal(c, httpx.Principal{UserID: sub, Roles: roles})
			authenticated = true
		}

		method, path := c.Request.Method, c.Request.URL.Path
		switch {
		case isPublic(method, path):
		case !authenticated:
			unauthorized(c)
			return
		case path == "/api/admin" || strings.HasPrefix(path, "/api/admin/"):
			if p, _ := httpx.PrincipalFrom(c); !p.IsAdmin() {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
		}
		c.Next()
	}
}

func isPublic(method, path string) bool {
	switch method {
	case http.MethodPost:
		return path == "/api/auth/login" || path == "/api/auth/refresh" || path == "/api/auth/logout"
	case http.MethodGet:
		return path == "/api/animals" || strings.HasPrefix(path, "/api/animals/") ||
			path == "/v3/api-docs" || strings.HasPrefix(path, "/v3/api-docs/") ||
			strings.HasPrefix(path, "/swagger-ui/") || path == "/swagger-ui.html"
	}
	return false
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	c.AbortWithStatus(http.StatusUnauthorized)
}
