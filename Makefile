.PHONY: help build-web test up down logs

HAS_DOCKER_COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo 1 || echo 0)
HAS_PODMAN_COMPOSE := $(shell podman-compose --version >/dev/null 2>&1 && echo 1 || echo 0)
GO_BIN             := $(shell command -v go 2>/dev/null)

help:
	@echo "Comandos disponíveis para O Jogo do Senhorio (v3.0):"
	@echo "  make up        - Sobe PostgreSQL + Servidor Go + Tabuleiro Web (porta 8080)"
	@echo "  make down      - Encerra os containers da aplicação"
	@echo "  make test      - Executa toda a suíte de testes do motor autoritativo em Go"
	@echo "  make build-web - Compila o frontend React/TypeScript (web/dist)"
	@echo "  make logs      - Exibe os logs do servidor em tempo real"

build-web:
	cd web && npm install && npm run build

test:
	@if [ -n "$(GO_BIN)" ]; then \
		go test -count=1 ./... -v; \
	else \
		podman run --rm -v "$(PWD):/app:Z" -w /app docker.io/library/golang:1.24-alpine go test -count=1 ./... -v; \
	fi

up:
	@if [ "$(HAS_DOCKER_COMPOSE)" = "1" ]; then \
		docker compose up --build -d; \
	elif [ "$(HAS_PODMAN_COMPOSE)" = "1" ]; then \
		podman-compose up --build -d; \
	else \
		echo "Iniciando stack via Podman nativo (rede senhorio-net)..."; \
		podman network inspect senhorio-net >/dev/null 2>&1 || podman network create senhorio-net; \
		podman volume inspect senhorio-pgdata >/dev/null 2>&1 || podman volume create senhorio-pgdata; \
		podman ps --format '{{.Names}}' | grep -q '^senhorio-postgres$$' || ( \
			podman rm -f senhorio-postgres >/dev/null 2>&1 || true; \
			podman run -d --name senhorio-postgres --network senhorio-net \
				-e POSTGRES_USER=senhorio \
				-e POSTGRES_PASSWORD=senhorio_secret \
				-e POSTGRES_DB=ojogodosenhorio \
				-v senhorio-pgdata:/var/lib/postgresql/data \
				-v "$(PWD)/migrations/001_init_schema.sql:/docker-entrypoint-initdb.d/001_init_schema.sql:ro,Z" \
				-p 5432:5432 \
				docker.io/library/postgres:17-alpine \
		); \
		podman build -t localhost/ojogodosenhorio:3.0 -f Dockerfile .; \
		podman rm -f senhorio-server >/dev/null 2>&1 || true; \
		podman run -d --name senhorio-server --network senhorio-net \
			-e PORT=8080 \
			-e DATABASE_URL="postgres://senhorio:senhorio_secret@senhorio-postgres:5432/ojogodosenhorio?sslmode=disable" \
			-p 8080:8080 \
			localhost/ojogodosenhorio:3.0; \
	fi
	@echo "O Jogo do Senhorio ativo em http://localhost:8080"

down:
	@if [ "$(HAS_DOCKER_COMPOSE)" = "1" ]; then \
		docker compose down; \
	elif [ "$(HAS_PODMAN_COMPOSE)" = "1" ]; then \
		podman-compose down; \
	else \
		podman rm -f senhorio-server senhorio-postgres >/dev/null 2>&1 || true; \
	fi

logs:
	@podman logs -f senhorio-server 2>/dev/null || docker compose logs -f
