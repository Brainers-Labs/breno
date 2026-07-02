# ==============================================================================
# Company Brain — Monorepo CLI Shortcuts (Makefile)
# ==============================================================================

.PHONY: dev build test lint up down rebuild clean ps help

# Path to the docker command in standard systems or absolute Application paths
DOCKER_BIN := docker

help:
	@echo "Company Brain Monorepo CLI Shortcuts:"
	@echo "  make up          - Start local Docker Compose database container stack"
	@echo "  make down        - Shut down local Docker database container stack"
	@echo "  make rebuild     - Rebuild and start container stack"
	@echo "  make ps          - View active Docker container statuses"
	@echo "  make logs        - Follow logs of all active containers"
	@echo "  make clean       - Stop containers, delete database volume storage, clear node caches"
	@echo "  make dev         - Launch developer mode for web and api"
	@echo "  make build       - Execute compilation builds"
	@echo "  make test        - Execute test suites"
	@echo "  make lint        - Run static code checks"

up:
	$(DOCKER_BIN) compose up -d

down:
	$(DOCKER_BIN) compose down

rebuild:
	$(DOCKER_BIN) compose up --build -d

ps:
	$(DOCKER_BIN) compose ps

logs:
	$(DOCKER_BIN) compose logs -f

clean:
	$(DOCKER_BIN) compose down -v
	rm -rf .next/ apps/web/.next/ apps/api/bin/
	@echo "Clean complete."

dev:
	@echo "Running local dev servers..."
	pnpm dev:web & cd apps/api && go run cmd/server/main.go

build:
	cd apps/api && go build -o bin/api cmd/server/main.go
	pnpm --filter web build

test:
	cd apps/api && go test -v ./...

lint:
	@echo "TODO: Setup linter packages"
