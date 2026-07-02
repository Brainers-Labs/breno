# Extractor Architecture Specification

This document details the extractor design patterns, factory models, and performance considerations.

## 1. Extractor Interface & Output Model
```go
type ExtractedDocument struct {
    RawText        string
    PageCount      int
    WordCount      int
    CharacterCount int
    Language       string
    Metadata       map[string]string
}

type Extractor interface {
    Supports(mime string) bool
    Extract(ctx context.Context, file io.Reader) (ExtractedDocument, error)
}
```

## 2. Factory Registry Pattern
We implement an Extractor Registry inside `internal/infrastructure/extractor/registry.go`:
```go
type Registry struct {
    extractors []Extractor
}
```
*   During bootstrap, we load:
    *   `TextExtractor` (Handles `text/plain` and `text/markdown`)
    *   `DocxExtractor` (Handles `application/vnd.openxmlformats-officedocument.wordprocessingml.document`)
    *   `PdfExtractor` (Handles `application/pdf`)
*   To resolve extractors:
    ```go
    func (r *Registry) Get(mime string) (Extractor, error) {
        for _, ext := range r.extractors {
            if ext.Supports(mime) {
                return ext, nil
            }
        }
        return nil, fmt.Errorf("unsupported MIME format: %s", mime)
    }
    ```

## 3. Streaming vs In-Memory Decoupling
To avoid memory exhaustion when parsing large documents, extractors use stream readers:
*   **TXT/MD**: Streams directly via buffered scanner buffers.
*   **DOCX**: Uses `archive/zip` natively on file descriptors.
*   **PDF**: Scans structures without loading the entire binary payload into RAM.
