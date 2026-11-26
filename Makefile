# ==============================================================================
# Breno — monorepo shortcuts
# ==============================================================================

.PHONY: dev build test test-integration lint up down rebuild clean ps logs help

DOCKER_BIN ?= docker

help:
	@echo "Breno:"
	@echo "  make up               - start the local Docker stack"
	@echo "  make down             - stop the local stack"
	@echo "  make rebuild          - rebuild and start the stack"
	@echo "  make ps               - container status"
	@echo "  make logs             - follow container logs"
	@echo "  make clean            - stop containers and remove volumes"
	@echo "  make dev              - web + API dev servers"
	@echo "  make build            - build the API and web app"
	@echo "  make test             - Go + SDK unit tests"
	@echo "  make test-integration - Go tests against the compose services"
	@echo "  make lint             - gofmt, go vet and the web typecheck"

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

dev:
	pnpm dev:web & cd apps/api && go run cmd/server/main.go

build:
	cd apps/api && go build -o bin/api cmd/server/main.go
	pnpm --filter web build

test:
	cd apps/api && go test ./...
	cd packages/sdk-go && go test ./...

test-integration:
	$(DOCKER_BIN) compose up -d postgres neo4j redis minio
	cd apps/api && TEST_PG_DSN="postgres://postgres:postgres@localhost:5432/company_brain_dev?sslmode=disable" \
		TEST_REDIS_ADDR="localhost:6379" go test ./...

lint:
	@UNFORMATTED=$$(cd apps/api && gofmt -l .); \
	if [ -n "$$UNFORMATTED" ]; then echo "Unformatted Go files:"; echo "$$UNFORMATTED"; exit 1; fi
	cd apps/api && go vet ./...
	pnpm --filter web exec tsc --noEmit
