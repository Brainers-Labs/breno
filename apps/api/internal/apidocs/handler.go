package apidocs

import (
	_ "embed"
	"net/http"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
)

// specYAML is the canonical API contract, embedded so the running binary can
// serve it without depending on the repo layout at runtime. It is kept
// byte-identical to docs/openapi.yaml by TestEmbeddedSpecMatchesRepo.
//
//go:embed openapi.yaml
var specYAML []byte

var (
	specOnce sync.Once
	specJSON []byte
)

// specAsJSON parses the embedded YAML into an OpenAPI document once and caches
// its JSON encoding. On any parse failure it falls back to a minimal-but-valid
// stub so the endpoint never hard-fails.
func specAsJSON() []byte {
	specOnce.Do(func() {
		doc, err := openapi3.NewLoader().LoadFromData(specYAML)
		if err != nil {
			specJSON = []byte(`{"openapi":"3.1.0","info":{"title":"BrainersOS API","version":"1.0.0"}}`)
			return
		}
		out, err := doc.MarshalJSON()
		if err != nil {
			specJSON = []byte(`{"openapi":"3.1.0","info":{"title":"BrainersOS API","version":"1.0.0"}}`)
			return
		}
		specJSON = out
	})
	return specJSON
}

// Handler serves the real OpenAPI contract as JSON at /openapi.json, replacing
// the previous three-line hardcoded stub so SDK generators and clients see the
// actual API surface.
func Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(specAsJSON())
	}
}
