// Package config lê a configuração das variáveis de ambiente (mesmos nomes e defaults da versão Java).
package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Dev         bool // APP_PROFILE=dev: segredo JWT de dev + seeders
	Port        string
	DatabaseURL string
	JWTSecret   []byte
	AccessTTL   time.Duration
	RefreshTTL  time.Duration
	Storage     Storage
	DevAdmin    struct{ Email, Password string }
	Sampling    float64
}

type Storage struct {
	Endpoint      string
	Region        string
	Bucket        string
	AccessKey     string
	SecretKey     string
	PublicBaseURL string
	PathStyle     bool
	PresignTTL    time.Duration
	MaxFileSize   int64
}

// String não expõe segredos em log.
func (s Storage) String() string {
	return "Storage{endpoint=" + s.Endpoint + ", region=" + s.Region + ", bucket=" + s.Bucket +
		", accessKey=***, secretKey=***, publicBaseURL=" + s.PublicBaseURL + "}"
}

const devJWTSecret = "dev-only-secret-change-me-0123456789abcdef"

func Load() (Config, error) {
	c := Config{
		Dev:        env("APP_PROFILE", "") == "dev",
		Port:       env("SERVER_PORT", "8080"),
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 7 * 24 * time.Hour,
		Storage: Storage{
			Endpoint:      env("S3_ENDPOINT", "http://localhost:9000"),
			Region:        env("S3_REGION", "us-east-1"), // Em Cloudflare R2, usar "auto"
			Bucket:        env("S3_BUCKET", "casa-do-viralata"),
			AccessKey:     env("S3_ACCESS_KEY", "minioadmin"),
			SecretKey:     env("S3_SECRET_KEY", "minioadmin"),
			PublicBaseURL: env("S3_PUBLIC_BASE_URL", "http://localhost:9000/casa-do-viralata"),
			PathStyle:     env("S3_PATH_STYLE_ACCESS", "true") == "true",
			PresignTTL:    10 * time.Minute,
			MaxFileSize:   5 * 1024 * 1024,
		},
	}
	c.DevAdmin.Email, c.DevAdmin.Password = "admin@example.com", "admin12345"

	secret := os.Getenv("JWT_SECRET")
	if secret == "" && c.Dev {
		secret = devJWTSecret
	}
	if secret == "" {
		return c, errors.New("JWT_SECRET não configurado: defina JWT_SECRET ou rode com APP_PROFILE=dev")
	}
	if len(secret) < 32 {
		return c, errors.New("JWT_SECRET deve ter ao menos 32 bytes")
	}
	c.JWTSecret = []byte(secret)

	dsn, err := databaseURL(env("DB_URL", "jdbc:postgresql://localhost:5432/users"),
		env("DB_USERNAME", "users"), env("DB_PASSWORD", "users"))
	if err != nil {
		return c, err
	}
	c.DatabaseURL = dsn

	c.Sampling, err = strconv.ParseFloat(env("TRACING_SAMPLING_PROBABILITY", "1.0"), 64)
	if err != nil {
		return c, errors.New("TRACING_SAMPLING_PROBABILITY inválido")
	}
	return c, nil
}

// databaseURL aceita a URL JDBC da versão Java (jdbc:postgresql://...) ou uma URL postgres:// e injeta usuário/senha.
func databaseURL(raw, user, password string) (string, error) {
	u, err := url.Parse(strings.TrimPrefix(raw, "jdbc:"))
	if err != nil || (u.Scheme != "postgresql" && u.Scheme != "postgres") {
		return "", errors.New("DB_URL inválida")
	}
	if u.User == nil {
		u.User = url.UserPassword(user, password)
	}
	q := u.Query()
	if !q.Has("sslmode") {
		q.Set("sslmode", "disable") // o driver JDBC também não exige TLS por padrão
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}
