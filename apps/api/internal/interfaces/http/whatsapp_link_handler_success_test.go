package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/config"

	"github.com/google/uuid"
)

type fakeWhatsApp struct {
	reqErr, statusErr       error
	code, phone             string
	verified                bool
	expires                 time.Time
}

func (f *fakeWhatsApp) RequestLink(context.Context, uuid.UUID, uuid.UUID, string) (string, time.Time, error) {
	return f.code, f.expires, f.reqErr
}
func (f *fakeWhatsApp) LinkStatus(context.Context, uuid.UUID) (string, bool, error) {
	return f.phone, f.verified, f.statusErr
}

func TestWhatsAppLinkHandler_RequestAndStatus(t *testing.T) {
	expires := time.Now().UTC().Add(10 * time.Minute)
	f := &fakeWhatsApp{code: "ABC123", expires: expires, phone: "+1555", verified: true}
	h := NewWhatsAppLinkHandler(config.WhatsAppConfig{DisplayNumber: "+1999"}, f)

	rec := httptest.NewRecorder()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"phone_number":"+1555"}`)), uuid.New())
	h.RequestLink(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("request status = %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Data struct {
			Code          string `json:"code"`
			DisplayNumber string `json:"display_number"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Code != "ABC123" || body.Data.DisplayNumber != "+1999" {
		t.Fatalf("body = %+v", body.Data)
	}

	rec = httptest.NewRecorder()
	h.RequestLink(rec, withIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`)), uuid.New()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	f.reqErr = errors.New("bad number")
	h.RequestLink(rec, withIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"phone_number":"x"}`)), uuid.New()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("request error = %d", rec.Code)
	}

	f.statusErr = errors.New("db")
	rec = httptest.NewRecorder()
	h.Status(rec, withIdentity(httptest.NewRequest(http.MethodGet, "/", nil), uuid.New()))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
}
