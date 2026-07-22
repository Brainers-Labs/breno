package http

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/application/whatsapp"
	"company-brain/api/internal/config"
	"company-brain/api/internal/shared/response"
)

// WhatsAppLinkHandler is the authenticated side of account-linking (G2): a
// logged-in user requests a code here, then proves ownership of the number
// by texting it to the bot from that phone — the webhook side
// (WhatsAppWebhookHandler) is what actually marks it verified.
type WhatsAppLinkHandler struct {
	cfg config.WhatsAppConfig
	svc *whatsapp.Service
}

func NewWhatsAppLinkHandler(cfg config.WhatsAppConfig, svc *whatsapp.Service) *WhatsAppLinkHandler {
	return &WhatsAppLinkHandler{cfg: cfg, svc: svc}
}

type requestLinkRequest struct {
	PhoneNumber string `json:"phone_number"`
}

// RequestLink issues a fresh code for the caller's org to text in.
func (h *WhatsAppLinkHandler) RequestLink(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req requestLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	code, expiresAt, err := h.svc.RequestLink(r.Context(), id.OrganizationID, id.UserID, req.PhoneNumber)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "LINK_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"code":           code,
		"expires_at":     expiresAt,
		"display_number": h.cfg.DisplayNumber,
	}, nil)
}

// Status reports the org's current link (if any) and whether it's verified.
func (h *WhatsAppLinkHandler) Status(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	phoneNumber, verified, _ := h.svc.LinkStatus(r.Context(), id.OrganizationID)
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"phone_number":   phoneNumber,
		"verified":       verified,
		"display_number": h.cfg.DisplayNumber,
	}, nil)
}
