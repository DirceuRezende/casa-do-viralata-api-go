# Casa do Vira-Lata API (Go)

Porte para Go 1.27 da API Java/Spring Boot (`../casa-do-viralata-api-java`): mesmo contrato HTTP, mesmo schema
Postgres e tokens JWT compatíveis entre as duas versões.

```bash
docker compose up -d                 # Postgres (5432) + Grafana LGTM (3001) + MinIO (9000)
APP_PROFILE=dev go run ./cmd/api      # segredo JWT de dev, admin admin@example.com / admin12345 e catálogo inicial
go test ./...                         # precisa do Docker (Testcontainers)
```

## Configuração (variáveis de ambiente)

| Variável | Default |
|---|---|
| `APP_PROFILE` | vazio (`dev` liga segredo JWT de dev e seeders) |
| `SERVER_PORT` | `8080` |
| `JWT_SECRET` | obrigatório fora do dev (mín. 32 bytes) |
| `DB_URL` | `jdbc:postgresql://localhost:5432/users` (aceita também `postgres://...`) |
| `DB_USERNAME` / `DB_PASSWORD` | `users` / `users` |
| `S3_ENDPOINT`, `S3_REGION`, `S3_BUCKET` | MinIO do compose, `us-east-1`, `casa-do-viralata` |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | `minioadmin` |
| `S3_PUBLIC_BASE_URL` | `http://localhost:9000/casa-do-viralata` |
| `S3_PATH_STYLE_ACCESS` | `true` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://localhost:4318` (e demais `OTEL_*` padrão do SDK) |
| `TRACING_SAMPLING_PROBABILITY` | `1.0` |

## Migrations

SQL em `internal/postgres/migrations`, embutido no binário e aplicado no startup pelo golang-migrate.
Nunca edite uma migration já aplicada: crie a próxima (`000006_descricao.up.sql`).

Banco que já foi migrado pelo Flyway da versão Java: o golang-migrate não lê `flyway_schema_history`.
Em dev, recrie o volume (`docker compose down -v`); num banco que precisa ser mantido, marque a versão uma vez:
`migrate -path internal/postgres/migrations -database "pgx5://users:users@localhost:5432/users?sslmode=disable" force 5`.

## Endpoints

Swagger UI em `http://localhost:8080/swagger-ui.html`, spec OpenAPI em `/v3/api-docs`
(`internal/server/openapi.json`, mantida à mão: mudou rota, atualize a spec). Coleção do Postman em `postman/`.

## Estrutura

```
cmd/api/            main: config, telemetria, migrations, seed de dev, servidor e shutdown gracioso
internal/
  config/           variáveis de ambiente
  postgres/         pool pgx (com tracing) + migrations embutidas
  httpx/            ProblemDetail, erros → status, query params, usuário autenticado
  apperr/           erros que viram 400/404/502
  auth/             login/refresh/logout, JWT, bcrypt, middleware de acesso por rota
  user/             usuário: regras, store SQL, serviço, rotas /api/users
  animal/           catálogo: regras, filtros SQL, presign S3, serviço, rotas públicas e de admin, seed
  server/           monta o gin com tudo + OpenAPI/Swagger
  telemetry/        traces, métricas e logs OTLP
```

Cada pacote de feature tem `<feature>.go` (tipos e regras), `store.go` (SQL), `service.go` (casos de uso) e
`handler.go` (HTTP). O serviço declara as interfaces de que precisa; os testes usam fakes em memória.

## Imagem Docker

```bash
docker build -t casa-do-viralata-api .
docker run --rm -p 8080:8080 --network casa-do-viralata-api-go_default \
  -e JWT_SECRET=<mín. 32 bytes> -e DB_URL=postgres://users:users@postgres:5432/users \
  -e OTEL_EXPORTER_OTLP_ENDPOINT=http://lgtm:4318 -e S3_ENDPOINT=http://minio:9000 \
  casa-do-viralata-api
```
