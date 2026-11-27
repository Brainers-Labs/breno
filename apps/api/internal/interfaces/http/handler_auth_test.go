package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/config"
)

func TestCollectionsHandler_Unauthorized(t *testing.T) {
	h := NewCollectionsHandler(nil)
	for name, fn := range map[string]func(http.ResponseWriter, *http.Request){
		"create":  h.CreateCollection,
		"list":    h.ListCollections,
		"rename":  h.RenameCollection,
		"delete":  h.DeleteCollection,
		"add":     h.AddDocument,
		"remove":  h.RemoveDocument,
		"listdoc": h.ListDocuments,
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			fn(rec, httptest.NewRequest(http.MethodGet, "/collections", nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
	}
}

func TestWhatsAppLinkHandler_Unauthorized(t *testing.T) {
	h := NewWhatsAppLinkHandler(config.WhatsAppConfig{}, nil)
	for name, fn := range map[string]func(http.ResponseWriter, *http.Request){
		"request": h.RequestLink,
		"status":  h.Status,
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			fn(rec, httptest.NewRequest(http.MethodGet, "/whatsapp/link", nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
	}
}
