.PHONY: help build-web test up down logs

# Ambiente de desenvolvimento, isolado do docker-compose.yml de produção
export SENHORIO_PORT    ?= 18080
export SENHORIO_DB_PORT ?= 15432

COMPOSE := $(shell docker compose version >/dev/null 2>&1 && echo docker compose || echo podman-compose) -f compose.dev.yml
DOCKER  := $(shell command -v docker >/dev/null 2>&1 && echo docker || echo podman)
GO_BIN  := $(shell command -v go 2>/dev/null)

help:
	@echo "Comandos disponíveis para O Jogo do Senhorio (v3.1):"
	@echo "  make up        - Sobe a stack de desenvolvimento (porta 18080; mude com SENHORIO_PORT)"
	@echo "  make down      - Encerra a stack de desenvolvimento"
	@echo "  make test      - Executa toda a suíte de testes do motor autoritativo em Go"
	@echo "  make build-web - Compila o frontend React/TypeScript (web/dist)"
	@echo "  make logs      - Exibe os logs do servidor em tempo real"

build-web:
	cd web && npm install && npm run build

test:
	@if [ -n "$(GO_BIN)" ]; then \
		go test -count=1 ./... -v; \
	else \
		$(DOCKER) run --rm -v "$(PWD):/app:Z" -w /app docker.io/library/golang:1.26-alpine go test -count=1 ./... -v; \
	fi

up:
	$(COMPOSE) up --build -d
	@echo "O Jogo do Senhorio (desenvolvimento) ativo em http://localhost:$(SENHORIO_PORT)"

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f server
