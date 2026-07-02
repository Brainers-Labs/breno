# Storage Architecture Specification

This document details the storage abstraction layer, directory layouts, and cloud migration plans for Company Brain.

## 1. Storage Interface Definition
All file write operations are decoupled from physical storage drivers via the `Storage` interface:
```go
type Storage interface {
    Save(ctx context.Context, path string, data io.Reader) (int64, error)
    Get(ctx context.Context, path string) (io.ReadCloser, error)
    Delete(ctx context.Context, path string) error
}
```

## 2. Directory Hierarchy & Naming
We enforce a deterministic directory structure:
`storage/{YYYY}/{MM}/{DD}/{document-id}/{original-filename}`
*   **Example**: `storage/2026/07/02/b67e3fde-8c71-4b7c-b986-76f3ba5ea8d3/report.pdf`
*   **Rationale**: Prevents directory scan performance drops (OS bottlenecks when flat folders exceed 10,000 files) and structures files chronologically for backups.

## 3. Cloud Migration Plan (MinIO / S3)
*   **Driver Swap**: Cloud migrations (e.g. to AWS S3 or MinIO) will require implementing a `S3Storage` struct that utilizes the `github.com/aws/aws-sdk-go-v2` package.
*   **Configuration**: S3 bucket names, regions, and access keys will be loaded into `config.Config` and injected into the constructor during DI bootstrapping.
*   **Zero Code Churn**: Use cases import the `Storage` interface, allowing drivers to be swapped without modifying ingestion pipeline orchestrators.
