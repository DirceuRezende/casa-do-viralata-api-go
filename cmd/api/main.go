// Comando api sobe a API HTTP da Casa do Vira-Lata.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dirceurezende/casa-do-viralata-api/internal/animal"
	"github.com/dirceurezende/casa-do-viralata-api/internal/auth"
	"github.com/dirceurezende/casa-do-viralata-api/internal/config"
	"github.com/dirceurezende/casa-do-viralata-api/internal/postgres"
	"github.com/dirceurezende/casa-do-viralata-api/internal/server"
	"github.com/dirceurezende/casa-do-viralata-api/internal/telemetry"
	"github.com/dirceurezende/casa-do-viralata-api/internal/user"
)

func main() {
	if err := run(); err != nil {
		slog.Error("falha ao subir a aplicação", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	shutdownTelemetry, err := telemetry.Setup(ctx, server.ServiceName, cfg.Sampling)
	if err != nil {
		return err
	}
	defer shutdownTelemetry(context.Background())

	if err := postgres.Migrate(cfg.DatabaseURL); err != nil {
		return err
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if cfg.Dev {
		if err := seedDev(ctx, cfg, db); err != nil {
			return err
		}
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	handler, err := server.New(db, cfg, animal.NewS3Storage(cfg.Storage))
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()
	slog.Info("API no ar", "addr", srv.Addr, "dev", cfg.Dev)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// seedDev cria o admin de dev e o catálogo inicial. Em produção o primeiro admin é provisionado por fora.
func seedDev(ctx context.Context, cfg config.Config, db *pgxpool.Pool) error {
	hash, err := auth.Bcrypt{}.Hash(cfg.DevAdmin.Password)
	if err != nil {
		return err
	}
	if err := user.NewService(user.NewStore(db)).EnsureAdmin(ctx, cfg.DevAdmin.Email, hash, server.Now()); err != nil {
		return err
	}
	return animal.Seed(ctx, animal.NewStore(db), server.Now())
}
