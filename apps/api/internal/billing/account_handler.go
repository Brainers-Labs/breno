package billing

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) ownerOnly(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return uuid.Nil, uuid.Nil, false
	}
	role, err := h.roles.MemberRole(r.Context(), id.UserID, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't check your role", nil)
		return uuid.Nil, uuid.Nil, false
	}
	if role != actionpolicy.RoleOwner {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "billing changes are owner-only", nil)
		return uuid.Nil, uuid.Nil, false
	}
	return id.OrganizationID, id.UserID, true
}

// Settings returns auto top-up settings (any member can see them).
func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	st, err := h.wallet.GetSettings(r.Context(), id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't load billing settings", nil)
		return
	}
	st.CardSetupAvailable = h.stripe != nil && h.stripe.Configured()
	role, _ := h.roles.MemberRole(r.Context(), id.UserID, id.OrganizationID)
	response.JSON(w, http.StatusOK, map[string]any{"settings": st, "can_change": role == actionpolicy.RoleOwner}, nil)
}

// SaveAutoTopUp sets {enabled, threshold, pack_id}.
func (h *Handler) SaveAutoTopUp(w http.ResponseWriter, r *http.Request) {
	org, _, ok := h.ownerOnly(w, r)
	if !ok {
		return
	}
	var in struct {
		Enabled   bool   `json:"enabled"`
		Threshold int64  `json:"threshold"`
		PackID    string `json:"pack_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid body", nil)
		return
	}
	st, err := h.wallet.SaveAutoTopUp(r.Context(), org, in.Enabled, in.Threshold, in.PackID)
	if err != nil {
		code := http.StatusBadRequest
		if !errors.Is(err, ErrNeedsCard) && !errors.Is(err, ErrUSDOnly) {
			code = http.StatusInternalServerError
		}
		response.Error(w, code, "AUTO_TOPUP_INVALID", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, st, nil)
}

// CardSetup starts a Stripe setup session to save a card.
func (h *Handler) CardSetup(w http.ResponseWriter, r *http.Request) {
	org, user, ok := h.ownerOnly(w, r)
	if !ok {
		return
	}
	if h.stripe == nil || !h.stripe.Configured() {
		response.Error(w, http.StatusServiceUnavailable, "PAYMENTS_NOT_CONFIGURED", "card payments aren't configured on this server yet (Stripe keys)", nil)
		return
	}
	st, err := h.wallet.GetSettings(r.Context(), org)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't load billing settings", nil)
		return
	}
	email, _ := h.wallet.UserEmail(r.Context(), user)
	url, customerID, err := h.stripe.CreateCardSetup(r.Context(), org, st.customerID, email)
	if err != nil {
		h.log.Warn("billing: card setup failed", "error", err)
		response.Error(w, http.StatusBadGateway, "STRIPE_ERROR", "couldn't start card setup with Stripe", nil)
		return
	}
	if customerID != st.customerID {
		if err := h.wallet.saveCustomer(r.Context(), org, customerID); err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't save the Stripe customer", nil)
			return
		}
	}
	response.JSON(w, http.StatusOK, map[string]any{"setup_url": url}, nil)
}

// RemoveCard forgets the saved card (auto top-up turns off).
func (h *Handler) RemoveCard(w http.ResponseWriter, r *http.Request) {
	org, _, ok := h.ownerOnly(w, r)
	if !ok {
		return
	}
	st, err := h.wallet.RemoveCard(r.Context(), org)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't remove the card", nil)
		return
	}
	response.JSON(w, http.StatusOK, st, nil)
}

func dateRange(r *http.Request, defaultDays int) (time.Time, time.Time) {
	to := time.Now().UTC().AddDate(0, 0, 1).Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -defaultDays)
	if v, err := time.Parse("2006-01-02", r.URL.Query().Get("from")); err == nil {
		from = v
	}
	if v, err := time.Parse("2006-01-02", r.URL.Query().Get("to")); err == nil {
		to = v.AddDate(0, 0, 1) // inclusive
	}
	if to.Before(from) {
		from, to = to, from
	}
	if to.Sub(from) > 366*24*time.Hour {
		from = to.AddDate(-1, 0, 0)
	}
	return from, to
}

// Invoices lists purchases (?from=YYYY-MM-DD&to=YYYY-MM-DD; default 1 year).
func (h *Handler) Invoices(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	from, to := dateRange(r, 365)
	list, err := h.wallet.Invoices(r.Context(), id.OrganizationID, from, to)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't load invoices", nil)
		return
	}
	response.JSON(w, http.StatusOK, list, nil)
}

// InvoicePDFHandler downloads one receipt.
func (h *Handler) InvoicePDFHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	invID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid invoice id", nil)
		return
	}
	x, org, err := h.wallet.Invoice(r.Context(), id.OrganizationID, invID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "invoice not found", nil)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, x.Number))
	_, _ = w.Write(InvoicePDF(x, org))
}

// ExportInvoices downloads every receipt in the range as a zip.
func (h *Handler) ExportInvoices(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	from, to := dateRange(r, 90)
	data, n, err := h.wallet.InvoicesZip(r.Context(), id.OrganizationID, from, to)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't build the export", nil)
		return
	}
	if n == 0 {
		response.Error(w, http.StatusNotFound, "NO_INVOICES", "no invoices in that date range", nil)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="breno-invoices-%s-to-%s.zip"`, from.Format("2006-01-02"), to.AddDate(0, 0, -1).Format("2006-01-02")))
	_, _ = w.Write(data) // #nosec G705 -- response is application/zip or text/plain, not HTML
}

// UsageHandler is the analytics view (?from&to, default 30 days).
func (h *Handler) UsageHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	from, to := dateRange(r, 30)
	u, err := h.wallet.Usage(r.Context(), id.OrganizationID, from, to)
	if err != nil {
		h.log.Warn("billing: usage", "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "couldn't load usage", nil)
		return
	}
	response.JSON(w, http.StatusOK, u, nil)
}
