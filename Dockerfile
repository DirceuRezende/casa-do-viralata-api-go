# syntax=docker/dockerfile:1

# ---- build: binário estático. Cache de módulos e build entre builds (BuildKit).
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
# Testes ficam fora do build da imagem: precisam de Docker (Testcontainers). Rode go test ./... no CI antes.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

# ---- runtime: só o binário, usuário sem root
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
