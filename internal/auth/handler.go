package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/dirceurezende/casa-do-viralata-api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(r gin.IRouter) {
	r.POST("/api/auth/login", h.login)
	r.POST("/api/auth/refresh", h.refreshToken)
	r.POST("/api/auth/logout", h.logout)
}

type tokenResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	TokenType    string `json:"tokenType"`
	ExpiresIn    int64  `json:"expiresIn"`
}

func (h *Handler) login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,max=320"`
		Password string `json:"password" binding:"required,max=1024"`
	}
	if !bindNotBlank(c, &req, &req.Email, &req.Password) {
		return
	}
	pair, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	respond(c, pair, err, "Credenciais inválidas")
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required,max=1024"`
}

func (h *Handler) refreshToken(c *gin.Context) {
	var req refreshRequest
	if !bindNotBlank(c, &req, &req.RefreshToken) {
		return
	}
	pair, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	respond(c, pair, err, "Refresh token inválido ou expirado")
}

func (h *Handler) logout(c *gin.Context) {
	var req refreshRequest
	if !bindNotBlank(c, &req, &req.RefreshToken) {
		return
	}
	if err := h.svc.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		httpx.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// bindNotBlank lê o JSON e rejeita campos só com espaços (o @NotBlank do Java).
func bindNotBlank(c *gin.Context, req any, fields ...*string) bool {
	if !httpx.BindJSON(c, req) {
		return false
	}
	for _, f := range fields {
		if strings.TrimSpace(*f) == "" {
			httpx.Problem(c, http.StatusBadRequest, "Corpo da requisição inválido")
			return false
		}
	}
	return true
}

func respond(c *gin.Context, pair TokenPair, err error, failure string) {
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		httpx.Problem(c, http.StatusUnauthorized, failure)
	case err != nil:
		httpx.Error(c, err)
	default:
		c.JSON(http.StatusOK, tokenResponse{pair.AccessToken, pair.RefreshToken, "Bearer", pair.ExpiresIn})
	}
}
