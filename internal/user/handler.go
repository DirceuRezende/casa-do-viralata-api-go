package user

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(r gin.IRouter) {
	r.GET("/api/users", h.list)
	r.GET("/api/users/:id", h.get)
	r.PUT("/api/users/:id", h.update)
}

type page struct {
	Items []User `json:"items"`
	Page  int    `json:"page"`
	Size  int    `json:"size"`
	Total int    `json:"total"`
}

func (h *Handler) list(c *gin.Context) {
	if p, _ := httpx.PrincipalFrom(c); !p.IsAdmin() {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	pg, ok := httpx.IntQuery(c, "page", 0, 0, 1<<30)
	if !ok {
		return
	}
	size, ok := httpx.IntQuery(c, "size", 20, 1, 100)
	if !ok {
		return
	}
	items, total, err := h.svc.List(c.Request.Context(), pg, size)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, page{Items: items, Page: pg, Size: size, Total: total})
}

func (h *Handler) get(c *gin.Context) {
	id, ok := h.authorizedID(c)
	if !ok {
		return
	}
	u, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (h *Handler) update(c *gin.Context) {
	id, ok := h.authorizedID(c)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !httpx.BindJSON(c, &req) {
		return
	}
	u, err := h.svc.Rename(c.Request.Context(), id, req.Name)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// authorizedID libera ADMIN ou o próprio usuário (antes de validar o formato do id, como no Java) e parseia o id.
func (h *Handler) authorizedID(c *gin.Context) (uuid.UUID, bool) {
	raw := c.Param("id")
	if p, _ := httpx.PrincipalFrom(c); !p.IsAdmin() && p.UserID != raw {
		c.AbortWithStatus(http.StatusForbidden)
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		httpx.Problem(c, http.StatusBadRequest, "UserId inválido: "+raw)
		return uuid.UUID{}, false
	}
	return id, true
}
