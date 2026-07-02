# Company Brain — Development Runbook

This runbook is the definitive operational guide for initializing, managing, and troubleshooting the Company Brain local development environment.

---

## 1. Startup & Initialization

### Prerequisites
*   Ensure **Docker Desktop** is open and running.
*   Make sure you have copied the environment template:
    ```bash
    cp .env.example .env
    ```

### Starting the Environment
Start the PostgreSQL, Neo4j, Redis, Go backend, and Next.js frontend services:
```bash
make up
```
Or execute the raw command:
```bash
docker compose up -d
```

### Checking Startup Health
To verify that all services are online and responding:
*   Query the backend health route:
    ```bash
    curl -i http://localhost:8080/health
    ```
*   Query the Next.js development portal:
    ```bash
    curl -i http://localhost:3000/
    ```

---

## 2. Shutdown & Cleanup

### Stopping the Environment
Stop all running containers without destroying database volume data partitions:
```bash
make down
```

### Deleting Caches & Resetting Databases
To stop containers, delete the database named volumes (Postgres database, Neo4j graph, Redis cache), and clear node build directories:
```bash
make clean
```
*Warning: This action deletes all raw documents, evidence records, and node-graph entries. Databases will be re-initialized from scratch on the next boot.*

---

## 3. Logs Inspection

To follow logs for all active containers:
```bash
make logs
```
To inspect logs for a single service:
```bash
docker compose logs -f [backend | frontend | postgres | neo4j | redis]
```

---

## 4. Debugging & Tools Profiles

### Activating Visual Admin Tools
To debug database states visually during execution, spin up **Adminer** (for PostgreSQL) and **RedisInsight** (for Redis) using the `debug` Docker profile:
```bash
# Boots Postgres, Neo4j, Redis, Backend, Frontend, PLUS Adminer and RedisInsight
docker compose --profile debug up -d
```
*   **Adminer**: Accessible at `http://localhost:8081` (Select PostgreSQL, server: `cb-postgres`, credentials from `.env`).
*   **RedisInsight**: Accessible at `http://localhost:8001` (Connect to `cb-redis` on port `6379`).

---

## 5. Troubleshooting & Recovery

### 1. Postgres or Neo4j Containers Fail to Start
*   **Cause**: Port collision with local databases running on your host machine.
*   **Fix**: Stop any host processes binding to `5432` (Postgres) or `7474/7687` (Neo4j):
    ```bash
    # stop local services on macOS homebrew
    brew services stop postgresql
    brew services stop neo4j
    ```

### 2. Dependency Healthcheck Failures
*   **Symptoms**: `dependency failed to start: container cb-neo4j is unhealthy` or similar.
*   **Fix**: Check the Neo4j logs. Ensure the APOC plugin successfully installs. If the database files are corrupted, force a rebuild of data directories:
    ```bash
    make clean
    make rebuild
    ```
### 3. Recovering a Stalled Container
To force restart a single service without rebuilding others (e.g. backend):
```bash
docker compose restart backend
```
