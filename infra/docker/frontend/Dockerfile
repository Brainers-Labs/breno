# Development Dockerfile for Next.js Frontend
FROM node:20-alpine

# Install curl for health checks and bash for shell utilities
RUN apk add --no-cache curl bash

# Install pnpm package manager globally
RUN npm install -g pnpm@9.4.0

# Set the working directory to the monorepo root
WORKDIR /app

# Expose Next.js default development port
EXPOSE 3000

# Start Next.js application (installs dependencies on first boot)
CMD ["sh", "-c", "pnpm install && pnpm dev:web"]
