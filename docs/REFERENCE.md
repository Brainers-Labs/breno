# Company Brain — Reference (Information-Oriented)
## Platform API, SDK, and CLI Reference Manual

This manual provides detailed technical specifications for the Company Brain developer tools.

---

## 1. REST API Contract & Routes

The API runs by default on port `8080` under the `/api/v1` namespace.

### OpenAPI Specification
The canonical OpenAPI 3.0 specification is embedded in the binary and served dynamically as JSON at:
* `GET http://localhost:8080/api/v1/openapi.json`
* *Yaml Source Location*: [docs/openapi.yaml](file:///home/im-adam/Brainers/docs/openapi.yaml)

### Core Ingestion Endpoints
| Verb | Path | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/connectors` | Creates a new integration connector instance. |
| `POST` | `/api/v1/connectors/{id}/sync` | Triggers a background sync job. |
| `POST` | `/api/v1/intelligence/memory/remember` | Writes a fact to the Postgres/Neo4j memory layers. |
| `POST` | `/api/v1/intelligence/memory/consolidate` | Runs the RAG memory consolidation daemon. |
| `POST` | `/api/v1/search/query` | Executes a hybrid query (Postgres keyword + Neo4j Graph). |

---

## 2. Command-Line Interface (CLI) Reference

The `brainers` binary wraps the Go backend endpoints into terminal-friendly commands.

### Global Persistent Flags
* `--config <path>`: Specifies custom path to the configuration yaml (default is `~/.brainers/config.yaml`).
* `-p, --profile <name>`: Switches active connection profiles (default is `local`).
* `-o, --output <format>`: Adjusts stdout format (`table`, `json`, `yaml`, `csv`, `pretty`).

### Core Command Verbs
* **`brainers init`**: Initial setup command. Creates config folders.
* **`brainers login`**: Authenticates the terminal session.
* **`brainers doctor`**: Diagnostics analyzer. Checks backend connectivity and local database statuses.
* **`brainers recall <layer> [query]`**: Queries the memory engine.
* **`brainers remember <layer> <key> <val-json>`**: Commits a fact to memory.
* **`brainers serve mcp`**: Spawns the Model Context Protocol (MCP) server over standard I/O streams.

---

## 3. Go Client SDK Reference

The Go SDK package is located at [packages/sdk-go](file:///home/im-adam/Brainers/packages/sdk-go).

### `Config` Struct
Configure client parameters before execution:
```go
type Config struct {
    BaseURL    string         // target API url, e.g. "http://localhost:8080/api/v1"
    Token      string         // API Bearer authentication token
    MaxRetries int            // connection retry attempts (default: 3)
    Timeout    time.Duration  // connection timeout (default: 10s)
}
```

### Services
* **`MemoryService`**:
  * `Consolidate(ctx context.Context) (bool, error)`: Triggers memory consolidation.

---

## 4. TypeScript Client SDK Reference

The TypeScript SDK package is located at [packages/sdk-ts](file:///home/im-adam/Brainers/packages/sdk-ts).

### Interfaces
```typescript
export interface MemoryRecord {
  id: string;
  content: string;
  confidence: number;
  createdAt: string;
}

export interface ClientConfig {
  baseURL: string;
  token?: string;
}
```

### `MemoryService` Class
* **`consolidate(): Promise<boolean>`**: Sends a `POST` request to `/intelligence/memory/consolidate`.
