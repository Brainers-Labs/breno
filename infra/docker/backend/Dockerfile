# Development Dockerfile for Go Monolith Backend
FROM golang:1.26.11-alpine

# Install build dependencies, curl for health checks, and bash/git/ffmpeg/yt-dlp for utilities
RUN apk add --no-cache curl bash git build-base ffmpeg python3 yt-dlp

# Set the working directory to the monorepo root
WORKDIR /app

# Set Go runtime GC memory limit
ENV GOMEMLIMIT=512MiB

# Run the Go application from the pre-built binary if available, or fall back to go run
CMD ["sh", "-c", "if [ -f /tmp/server ]; then exec /tmp/server; elif [ -f bin/api ]; then exec bin/api; else exec go run apps/api/cmd/server/main.go; fi"]
