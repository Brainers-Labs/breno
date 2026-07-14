# Company Brain — Tutorials (Learning-Oriented)
## Master Developer Learning Pathway

Welcome to the Company Brain learning pathway. These tutorials are step-by-step lessons designed to get you from an empty workspace to a fully functioning local setup running your first memory sync and agent workflow.

---

## 1. Quick Start: Setting Up the Local Monolith

This tutorial guides you through booting the Company Brain service mesh (PostgreSQL, Neo4j, Redis, Go backend, and Next.js frontend) using Docker.

### Prerequisites
* **Docker & Docker Compose** (v2.20.0 or higher)
* **Node.js** (v20.x or higher)
* **Go** (v1.25 or higher)

### Step 1: Clone and Boot the Services
1. Navigate to the project root directory:
   ```bash
   cd /home/im-adam/Brainers
   ```
2. Start the core data infrastructure:
   ```bash
   docker compose up -d
   ```
   > [!NOTE]
   > This command spins up Postgres (with pgvector), Neo4j (for the entity relation graph), and Redis (for task state caching and SSE event subscription queues).

### Step 2: Initialize Database Schemas
1. Apply the relational database migrations:
   ```bash
   make migrate-up
   ```
2. Verify Neo4j connectivity by visiting `http://localhost:7474` (Neo4j Browser).

### Step 3: Run the Services
1. Start the Go REST API backend:
   ```bash
   cd apps/api
   go run cmd/server/main.go
   ```
2. In a separate terminal shell, start the Next.js web client:
   ```bash
   cd apps/web
   npm run dev
   ```
3. Open your browser and navigate to `http://localhost:3000` to access the Company Brain control console.

---

## 2. My First Memory Sync

Learn how to write a persistent memory record to the platform and query it back using the RAG search pipeline.

```mermaid
sequenceDiagram
    participant Dev as Developer / CLI
    participant API as Company Brain REST API
    participant PG as PostgreSQL (Evidence Storage)
    participant Neo as Neo4j (Entity Graph)
    
    Dev->>API: POST /intelligence/memory/remember
    API->>PG: Insert raw evidence record
    API->>Neo: Evolve nodes & update weights
    API-->>Dev: Success (Memory ID)
    
    Dev->>API: GET /search?q="VPN instructions"
    API->>Neo: Graph lookup & relevance calculation
    API-->>Dev: Return ranked memory chunks
```

### Step 1: Configure the CLI
Before using the command console, initialize your profile settings:
```bash
brainers init
brainers login
```
Select the default `local` profile when prompted.

### Step 2: Store the Memory
We will record a new system instruction regarding VPN connectivity configurations:
```bash
brainers remember engineering "VPN Setup" '{"instructions": "Use EMEA server emea-vpn.company.com", "port": 443}'
```

### Step 3: Recall the Memory
Now, run a semantic query to verify the RAG indexing pipeline correctly retrieves it:
```bash
brainers recall engineering "VPN instructions"
```
The CLI will output a table containing the exact key-value payload, confidence metrics, and decay status.

---

## 3. Invoking Your First Agent Workflow

In this lesson, you will trigger a multi-step workflow run, track its steps, and handle a human-in-the-loop approval gate.

### Step 1: List Available Workflows
Query the CLI catalog to find registered workflow runners:
```bash
brainers agents list
```

### Step 2: Trigger the Run
Start an execution run for target repository validation:
```bash
brainers workflows run --id repo-audit-pipeline --repo "im-adam/Brainers"
```
> [!IMPORTANT]
> The workflow will execute automatically until it encounters a preview or security verification step, where it will halt and wait in the `waiting_approval` state.

### Step 3: Approve the Step
1. Open the web dashboard at `http://localhost:3000/workflows`.
2. Locate your active run ID.
3. Review the execution logs of the pending step, and click **Approve** to resume the task pipeline.
