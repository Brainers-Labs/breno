# Development Dockerfile for Go Monolith Backend
FROM golang:1.25-alpine

# Install build dependencies, curl for health checks, and bash/git/ffmpeg/yt-dlp for utilities
RUN apk add --no-cache curl bash git build-base ffmpeg python3 yt-dlp

# Set the working directory to the monorepo root
WORKDIR /app

# Set Go runtime GC memory limit
ENV GOMEMLIMIT=512MiB

# Run the Go application from the root to allow workspace package resolution
CMD ["go", "run", "apps/api/cmd/server/main.go"]
