# Development Dockerfile for Go Monolith Backend
FROM golang:1.23-alpine

# Install build dependencies, curl for health checks, and bash/git for utilities
RUN apk add --no-cache curl bash git build-base

# Set the working directory to the monorepo root
WORKDIR /app

# Expose the API Port
EXPOSE 8080

# Run the Go application from the root to allow workspace package resolution
CMD ["go", "run", "apps/api/cmd/server/main.go"]
