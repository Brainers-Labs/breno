# Local Container Topology

This document describes the Docker container topology for local development of the Company Brain MVP.

---

## 1. Local Development Topology Diagram

```mermaid
graph TB
    subgraph Host Machine
        Browser[Web Browser\nhttp://localhost:3000]
        Postman[API Clients / curl\nhttp://localhost:8080]
        Neo4jBrowser[Neo4j Console\nhttp://localhost:7474]
        AdminerBrowser[Adminer Console\nhttp://localhost:8081]
    end

    subgraph Docker Subnet (cb-network)
        %% Applications
        frontend[cb-frontend\nNode 20 / Next.js]
        backend[cb-backend\nGo 1.23]

        %% Databases
        postgres[cb-postgres\nPostgres 17]
        neo4j[cb-neo4j\nNeo4j 5.26]
        redis[cb-redis\nRedis 7]

        %% Optional Admin Tools
        adminer[cb-adminer\nAdminer 4]
        redisinsight[cb-redisinsight\nRedisInsight 2]
    end

    %% Network Routing Mappings
    Browser -->|Port 3000| frontend
    Postman -->|Port 8080| backend
    Neo4jBrowser -->|Port 7474| neo4j
    AdminerBrowser -->|Port 8081| adminer

    frontend -->|HTTP| backend
    backend -->|SQL| postgres
    backend -->|Bolt| neo4j
    backend -->|TCP| redis
    adminer -->|SQL| postgres
    redisinsight -->|TCP| redis
```

---

## 2. Port Allocation Table

| Container Service | Image | External Port | Internal Port | Environment Variables Checked |
|---|---|---|---|---|
| `cb-frontend` | `node:20-alpine` | `3000` | `3000` | `APP_PORT`, `GLM_API_KEY` |
| `cb-backend` | `golang:1.23-alpine` | `8080` | `8080` | `APP_PORT`, `DB_HOST`, `REDIS_HOST` |
| `cb-postgres` | `postgres:17-alpine` | `5432` | `5432` | `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` |
| `cb-neo4j` | `neo4j:5.26-community`| `7474` (HTTP)<br>`7687` (Bolt) | `7474`<br>`7687` | `NEO4J_AUTH`, `NEO4J_PLUGINS` |
| `cb-redis` | `redis:7-alpine` | `6379` | `6379` | None (default ports) |
| `cb-adminer` | `adminer:4` | `8081` | `8080` | None (debug profile only) |
| `cb-redisinsight` | `redisinsight:latest` | `8001` | `8001` | None (debug profile only) |
