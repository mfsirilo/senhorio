# =============================================================================
# Multi-stage Dockerfile — O Jogo do Senhorio (v3.0)
# Compatível com Docker e Podman
# =============================================================================

# Stage 1: Build Frontend (React + TypeScript + Vite)
FROM docker.io/library/node:22-alpine AS web-builder
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build Authoritative Backend (Go)
FROM docker.io/library/golang:1.24-alpine AS go-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/senhorio-server ./cmd/server

# Stage 3: Minimal Production Runtime
FROM docker.io/library/alpine:3.20
WORKDIR /srv/app
COPY --from=go-builder /bin/senhorio-server /srv/app/senhorio-server
COPY --from=web-builder /app/web/dist /srv/app/web/dist
COPY migrations/ /srv/app/migrations/

ENV PORT=8080
ENV STATIC_DIR=/srv/app/web/dist
ENV MIGRATION_FILE=/srv/app/migrations/001_init_schema.sql

EXPOSE 8080
CMD ["/srv/app/senhorio-server"]
