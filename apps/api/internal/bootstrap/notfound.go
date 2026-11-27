package bootstrap

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func installNotFound(r chi.Router) {
// Fallback 404 handler
r.NotFound(func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"success":false,"error":{"code":"RESOURCE_NOT_FOUND","message":"Requested route is invalid"}}`))
})
}
