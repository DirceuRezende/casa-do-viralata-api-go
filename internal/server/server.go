// Package server monta o roteador HTTP com todas as rotas e dependências.
package server

import (
	_ "embed"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/dirceurezende/casa-do-viralata-api/internal/animal"
	"github.com/dirceurezende/casa-do-viralata-api/internal/auth"
	"github.com/dirceurezende/casa-do-viralata-api/internal/config"
	"github.com/dirceurezende/casa-do-viralata-api/internal/httpx"
	"github.com/dirceurezende/casa-do-viralata-api/internal/user"
)

const ServiceName = "user-template"

//go:embed openapi.json
var openapi []byte

// Now é o relógio da aplicação (UTC, como o Clock.systemUTC() da versão Java).
func Now() time.Time { return time.Now().UTC() }

// New monta o handler. storage é injetado para os testes trocarem o S3 por um fake.
func New(db *pgxpool.Pool, cfg config.Config, storage animal.PhotoStorage) (http.Handler, error) {
	tokens := auth.NewTokens(cfg.JWTSecret, cfg.AccessTTL)
	users := user.NewStore(db)
	authSvc, err := auth.NewService(users, auth.NewRefreshStore(db), auth.Bcrypt{}, tokens, cfg.RefreshTTL, Now)
	if err != nil {
		return nil, err
	}

	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(gin.Recovery(), otelgin.Middleware(ServiceName), auth.Middleware(tokens))
	r.NoRoute(func(c *gin.Context) { httpx.Problem(c, http.StatusNotFound, "Rota não encontrada") })
	r.NoMethod(func(c *gin.Context) { httpx.Problem(c, http.StatusMethodNotAllowed, "Método não permitido") })

	auth.NewHandler(authSvc).Register(r)
	user.NewHandler(user.NewService(users)).Register(r)
	animal.NewHandler(animal.NewService(animal.NewStore(db), storage, cfg.Storage.MaxFileSize, Now)).Register(r)

	// Swagger UI: clique em Authorize e cole o accessToken do /api/auth/login (sem "Bearer").
	r.GET("/v3/api-docs", func(c *gin.Context) { c.Data(http.StatusOK, "application/json", openapi) })
	r.GET("/swagger-ui/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("/v3/api-docs")))
	r.GET("/swagger-ui.html", func(c *gin.Context) { c.Redirect(http.StatusFound, "/swagger-ui/index.html") })
	return r, nil
}
