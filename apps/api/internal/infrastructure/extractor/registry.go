package extractor

import (
	"fmt"
)

type Registry interface {
	Register(e Extractor)
	Resolve(mime string) (Extractor, error)
}

type ExtractorRegistry struct {
	extractors []Extractor
}

func NewRegistry() Registry {
	return &ExtractorRegistry{
		extractors: make([]Extractor, 0),
	}
}

func (r *ExtractorRegistry) Register(e Extractor) {
	r.extractors = append(r.extractors, e)
}

func (r *ExtractorRegistry) Resolve(mime string) (Extractor, error) {
	for _, e := range r.extractors {
		if e.Supports(mime) {
			return e, nil
		}
	}
	return nil, fmt.Errorf("no registered extractor matches MIME: %s", mime)
}
