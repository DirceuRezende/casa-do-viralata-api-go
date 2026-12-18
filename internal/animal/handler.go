package animal

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
	"github.com/dirceurezende/casa-do-viralata-api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register liga as rotas públicas (/api/animals) e do backoffice (/api/admin/animals, só ADMIN pelo middleware).
func (h *Handler) Register(r gin.IRouter) {
	r.GET("/api/animals", h.listPublic)
	r.GET("/api/animals/featured", h.featured)
	r.GET("/api/animals/:idOrSlug", h.get)

	admin := r.Group("/api/admin/animals")
	admin.GET("", h.listAdmin)
	admin.GET("/:id", h.adminGet)
	admin.POST("", h.create)
	admin.PUT("/:id", h.update)
	admin.PATCH("/:id/status", h.changeStatus)
	admin.PATCH("/:id/featured", h.setFeatured)
	admin.DELETE("/:id", h.delete)
	admin.POST("/photos/presign", h.presign)
}

type page struct {
	Items []Animal `json:"items"`
	Page  int      `json:"page"`
	Size  int      `json:"size"`
	Total int      `json:"total"`
}

func (h *Handler) listPublic(c *gin.Context) {
	f, ok := parseFilter(c, false)
	if !ok {
		return
	}
	h.list(c, f, 12, 50, h.svc.ListPublic)
}

func (h *Handler) listAdmin(c *gin.Context) {
	f, ok := parseFilter(c, true)
	if !ok {
		return
	}
	h.list(c, f, 20, 100, h.svc.List)
}

func (h *Handler) list(c *gin.Context, f Filter, defSize, maxSize int,
	fn func(ctx context.Context, f Filter, page, size int) ([]Animal, int, error)) {
	pg, ok := httpx.IntQuery(c, "page", 0, 0, 1<<30)
	if !ok {
		return
	}
	size, ok := httpx.IntQuery(c, "pageSize", defSize, 1, maxSize)
	if !ok {
		return
	}
	items, total, err := fn(c.Request.Context(), f, pg, size)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, page{Items: items, Page: pg, Size: size, Total: total})
}

func (h *Handler) featured(c *gin.Context) {
	limit, ok := httpx.IntQuery(c, "limit", 4, 1, 12)
	if !ok {
		return
	}
	items, err := h.svc.Featured(c.Request.Context(), limit)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *Handler) get(c *gin.Context) {
	a, err := h.svc.Get(c.Request.Context(), c.Param("idOrSlug"))
	respond(c, http.StatusOK, a, err)
}

func (h *Handler) adminGet(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	a, err := h.svc.Get(c.Request.Context(), id.String())
	respond(c, http.StatusOK, a, err)
}

func (h *Handler) create(c *gin.Context) {
	var in Input
	if !httpx.BindJSON(c, &in) {
		return
	}
	a, err := h.svc.Create(c.Request.Context(), in)
	if err == nil {
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		c.Header("Location", scheme+"://"+c.Request.Host+c.Request.URL.Path+"/"+a.ID.String())
	}
	respond(c, http.StatusCreated, a, err)
}

func (h *Handler) update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in Input
	if !httpx.BindJSON(c, &in) {
		return
	}
	a, err := h.svc.Update(c.Request.Context(), id, in)
	respond(c, http.StatusOK, a, err)
}

func (h *Handler) changeStatus(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if !httpx.BindJSON(c, &req) {
		return
	}
	status, err := ParseStatus(req.Status)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	a, err := h.svc.ChangeStatus(c.Request.Context(), id, status)
	respond(c, http.StatusOK, a, err)
}

func (h *Handler) setFeatured(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req struct {
		Featured *bool `json:"featured"`
	}
	if !httpx.BindJSON(c, &req) {
		return
	}
	if req.Featured == nil {
		httpx.Problem(c, http.StatusBadRequest, "featured é obrigatório")
		return
	}
	a, err := h.svc.SetFeatured(c.Request.Context(), id, *req.Featured)
	respond(c, http.StatusOK, a, err)
}

func (h *Handler) delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		httpx.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) presign(c *gin.Context) {
	var req struct {
		ContentType   string `json:"contentType"`
		ContentLength int64  `json:"contentLength"`
	}
	if !httpx.BindJSON(c, &req) {
		return
	}
	up, err := h.svc.PresignPhoto(c.Request.Context(), req.ContentType, req.ContentLength)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, up)
}

func respond(c *gin.Context, status int, a *Animal, err error) {
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.JSON(status, a)
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Problem(c, http.StatusBadRequest, "AnimalId inválido: "+c.Param("id"))
		return uuid.UUID{}, false
	}
	return id, true
}

// parseFilter lê os filtros da query; "all" ou vazio = sem filtro. admin libera status e featured.
func parseFilter(c *gin.Context, admin bool) (Filter, bool) {
	var f Filter
	var err error
	enum := func(name string, parse func(string) error) {
		if v := strings.TrimSpace(c.Query(name)); err == nil && v != "" && !strings.EqualFold(v, "all") {
			err = parse(v)
		}
	}
	enum("species", func(v string) (e error) { f.Species, e = ParseSpecies(v); return })
	enum("size", func(v string) (e error) { f.Size, e = ParseSize(v); return })
	enum("ageGroup", func(v string) (e error) { f.AgeGroup, e = ParseAgeGroup(v); return })
	enum("sex", func(v string) (e error) { f.Sex, e = ParseSex(v); return })
	bools := map[string]**bool{"neutered": &f.Neutered, "vaccinated": &f.Vaccinated, "dewormed": &f.Dewormed,
		"goodWithKids": &f.GoodWithKids, "goodWithPets": &f.GoodWithPets}
	if admin {
		enum("status", func(v string) (e error) { f.Status, e = ParseStatus(v); return })
		bools = map[string]**bool{"featured": &f.Featured}
	}
	if err != nil {
		httpx.Error(c, err)
		return f, false
	}
	for name, dst := range bools {
		v, ok := httpx.BoolQuery(c, name)
		if !ok {
			return f, false
		}
		*dst = v
	}
	f.Query = strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(c.Query("q")) > 120 {
		httpx.Error(c, apperr.Invalid("Busca excede 120 caracteres"))
		return f, false
	}
	return f, true
}
