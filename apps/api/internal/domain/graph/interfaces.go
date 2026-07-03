package graph

import "context"

type CanonicalizationService interface {
	Canonicalize(name string) string
}

type GraphExporter interface {
	ExportJSON(ctx context.Context) ([]byte, error)
	ExportCSV(ctx context.Context) ([]byte, error)
}

type GraphImporter interface {
	ImportJSON(ctx context.Context, data []byte) error
	ImportCSV(ctx context.Context, data []byte) error
}
