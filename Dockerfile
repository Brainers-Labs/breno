# Root Dockerfile for the Go API.
#
# The deployment images live under infra/docker; this root file exists so a
# fresh clone can build and run the API without knowing the infra layout:
#   docker build -t breno-api .
#   docker run --env-file .env -p 8080:8080 breno-api
#
# Build context is the repository root.

FROM golang:1.26.11-alpine AS build

WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY apps/api/go.mod apps/api/go.sum ./apps/api/
RUN cd apps/api && go mod download

COPY apps/api ./apps/api
RUN cd apps/api && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/breno-api ./cmd/server

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata curl \
    && addgroup -S breno && adduser -S -G breno breno

WORKDIR /app

COPY --from=build /out/breno-api /app/breno-api
COPY migrations/postgres /app/migrations/postgres

USER breno

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD curl -fsS http://localhost:8080/api/v1/health/live || exit 1

ENTRYPOINT ["/app/breno-api"]
