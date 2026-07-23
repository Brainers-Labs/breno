# Development Dockerfile for Next.js Frontend
FROM node:20-alpine

# Install curl for health checks and bash for shell utilities
RUN apk add --no-cache curl bash

# Install pnpm package manager globally
RUN npm install -g pnpm@9.4.0

# Set the working directory to the monorepo root
WORKDIR /app

# Cap Node V8 Heap size for Next.js dev server memory control
ENV NODE_OPTIONS="--max-old-space-size=2048"

# Start Next.js application (installs dependencies on first boot)
CMD ["sh", "-c", "pnpm install && pnpm dev:web"]
