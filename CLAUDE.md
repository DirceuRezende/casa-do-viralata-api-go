# casa-do-viralata-api (Go)

API em Go 1.27 + gin + pgx, porte da versão Java (`../casa-do-viralata-api-java`). Pacote por feature em `internal/`.

## Comandos

```bash
docker compose up -d                 # Postgres + LGTM + MinIO de dev
go test ./...                        # precisa do Docker (Testcontainers)
APP_PROFILE=dev go run ./cmd/api      # JWT de dev + admin admin@example.com / admin12345
```

Uma tarefa está pronta quando `go vet ./...` e `go test ./...` passam.

## Convenções

- Identificadores em inglês; comentários, mensagens de erro e docs em português.
- Pacote por feature (`user`, `animal`, `auth`): `<feature>.go` regras, `store.go` SQL, `service.go`, `handler.go`.
- Interfaces pequenas declaradas por quem consome (o serviço), não por quem implementa. Sem ORM, sem DI: wiring em `internal/server` e `cmd/api`.
- Erros de domínio: `apperr.Invalid` (400), `apperr.ErrNotFound` (404), `apperr.UpstreamError` (502); o handler chama `httpx.Error`.
- Regras de acesso por rota ficam em `auth.Middleware` (global, vale também para 404/405); "ADMIN ou dono" no handler.
- O contrato HTTP é o da versão Java: JSON camelCase, ProblemDetail (`application/problem+json`), mesmos status. Não quebre o front.
- Mudou rota ou corpo? Atualize `internal/server/openapi.json`.

## Pegadinhas

- Enums vão para o banco em MAIÚSCULAS (herança do `@Enumerated` do JPA); a API usa minúsculas. O SQL faz `upper()`/`lower()`.
- Migration já aplicada nunca é editada: crie `00000N_*.up.sql` em `internal/postgres/migrations`.
- Senhas usam o formato do Spring (`{bcrypt}$2a$...`); o JWT tem as mesmas claims (`sub`, `roles`) que o Java emite.
