package http

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
)

// DemoAccessHandler redeems demo access links (migration 106): a public
// endpoint that trades a link's token for an ordinary viewer session.
type DemoAccessHandler struct {
	svc *platform.DemoAccessService
}

func NewDemoAccessHandler(svc *platform.DemoAccessService) *DemoAccessHandler {
	return &DemoAccessHandler{svc: svc}
}

// Redeem is POST /auth/demo-access {"token": "bdm_..."}. The response is the
// same session a password login returns.
func (h *DemoAccessHandler) Redeem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "a token is required", nil)
		return
	}
	res, err := h.svc.Redeem(r.Context(), strings.TrimSpace(req.Token), demoClientIP(r), r.Header.Get("User-Agent"))
	if err != nil {
		switch {
		case errors.Is(err, platform.ErrDemoLinkExhausted):
			response.Error(w, http.StatusForbidden, "DEMO_LINK_EXHAUSTED", err.Error(), nil)
		case errors.Is(err, platform.ErrDemoLinkExpired):
			response.Error(w, http.StatusForbidden, "DEMO_LINK_EXPIRED", err.Error(), nil)
		case errors.Is(err, platform.ErrDemoLinkRevoked):
			response.Error(w, http.StatusForbidden, "DEMO_LINK_REVOKED", err.Error(), nil)
		case errors.Is(err, platform.ErrDemoLinkInvalid), errors.Is(err, platform.ErrDemoNotViewer):
			response.Error(w, http.StatusForbidden, "DEMO_LINK_INVALID", platform.ErrDemoLinkInvalid.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "INTERNAL", "couldn't open the demo", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, res, nil)
}

// demoClientIP is the visitor's address for the audit trail: the first
// X-Forwarded-For hop (the web app forwards the browser's address), else the
// socket peer. It is only recorded, never used to decide access.
func demoClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
