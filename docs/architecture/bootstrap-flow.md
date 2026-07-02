# Monolith Bootstrap Lifecycle Sequence Flow

This document details the startup lifecycle sequence executed by the Go backend monolith.

---

## 1. Sequence Flow Diagram

```mermaid
sequenceDiagram
    autonumber
    actor CLI as Developer / Docker CMD
    participant Main as cmd/server/main.go
    participant Boot as internal/bootstrap/bootstrap.go
    participant Config as internal/config/config.go
    participant Logger as internal/logger/logger.go
    participant Container as internal/bootstrap/container.go
    participant Registry as internal/bootstrap/registry.go
    participant Router as chi.NewRouter()
    participant Health as internal/health/handler.go
    participant Server as net/http/Server

    CLI->>Main: Exec binary
    Main->>Boot: Run()
    
    %% Config & Logger Initialization
    Boot->>Config: LoadConfig() (Loads & validates .env)
    Config-->>Boot: Strongly-typed Config struct
    
    Boot->>Logger: InitLogger(logLevel, logFormat)
    Logger-->>Boot: slog JSON/Text Default Logger
    
    %% Dependency Injection
    Boot->>Container: NewContainer(Config)
    Container->>Container: sql.Open() (Postgres pool)
    Container-->>Boot: Container instance
    
    Boot->>Registry: NewServiceRegistry(Config, Container)
    Registry-->>Boot: ServiceRegistry instance
    
    %% Router & Middlewares Setup
    Boot->>Router: Initialize
    Boot->>Router: Mount Middleware Stack (RequestID -> CORS -> Security -> Logger -> Recovery -> Timeout -> ContentJSON)
    
    %% Mount Modules
    Boot->>Health: NewHealthHandler(...)
    Boot->>Router: Mount GET /api/v1/health
    
    %% Bind Listener
    Boot->>Server: ListenAndServe() (Async thread)
    Server-->>CLI: Listening on Port 8080
    
    %% Shutdown sequence
    Note over Boot: Block wait for SIGINT / SIGTERM
    CLI->>Boot: SIGTERM (Ctrl+C / docker stop)
    Boot->>Server: Shutdown(ctx) (Complete in-flight queries)
    Boot->>Container: Close() (Close connection pools)
    Boot-->>CLI: Process Exit 0
```
