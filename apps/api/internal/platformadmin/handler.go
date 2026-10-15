package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /platform-admin/*. Browsers never call it: the portal's own
// server does, with the administrator's session token as a bearer credential.
type Handler struct {
	svc       *Service
	authLimit func(http.Handler) http.Handler
	asker     http.Handler
}

// NewHandler wires the routes. authLimit is the API's sign-in rate limiter; it
// wraps every pre-session route.
func NewHandler(svc *Service, authLimit func(http.Handler) http.Handler) *Handler {
	if authLimit == nil {
		authLimit = func(h http.Handler) http.Handler { return h }
	}
	return &Handler{svc: svc, authLimit: authLimit}
}

type ctxKey int

const (
	adminKey ctxKey = iota
	sessionKey
)

func adminFrom(ctx context.Context) Admin       { a, _ := ctx.Value(adminKey).(Admin); return a }
func sessionFrom(ctx context.Context) uuid.UUID { s, _ := ctx.Value(sessionKey).(uuid.UUID); return s }

// SetAsker mounts the "Ask Breno" guide for signed-in administrators. It is
// optional: without it the route is absent.
func (h *Handler) SetAsker(a http.Handler) { h.asker = a }

// Routes mounts the portal's API.
func (h *Handler) Routes(r chi.Router) {
	// before a session: password, then a second factor
	r.Group(func(r chi.Router) {
		r.Use(h.authLimit)
		r.Post("/login", h.login)
		r.Post("/mfa/enroll/start", h.enrolStart)
		r.Post("/mfa/enroll/confirm", h.enrolConfirm)
		r.Post("/mfa/verify", h.mfaVerify)
	})

	r.Group(func(r chi.Router) {
		r.Use(h.require)
		r.Get("/me", h.me)
		r.Post("/logout", h.logout)
		r.Post("/change-password", h.changePassword)
		if h.asker != nil {
			r.Method("POST", "/ask", h.asker)
		}

		// monitoring: any administrator
		r.Get("/overview", h.overview)
		r.Get("/workspaces", h.workspaces)
		r.Get("/workspaces/{id}", h.workspace)
		r.Get("/users", h.users)
		r.Get("/billing", h.billing)
		r.Get("/billing/ledger", h.ledger)
		r.Get("/ingestion", h.ingestion)
		r.Get("/usage", h.usage)
		r.Get("/security", h.security)
		r.Get("/inbox", h.inbox)
		r.Get("/audit", h.audit)

		// support and billing actions: operators, after a second-factor re-check and a stated reason
		r.Group(func(r chi.Router) {
			r.Use(h.operator)
			r.Post("/workspaces/{id}/suspend", h.suspend)
			r.Post("/workspaces/{id}/reactivate", h.reactivate)
			r.Post("/workspaces/{id}/grant", h.grant)
			r.Post("/inbox/{id}/handled", h.handled)
		})
	})
}

// PublicContact is the unauthenticated route behind the website's contact form.
func (h *Handler) PublicContact(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    string `json:"name"`
		Email   string `json:"email"`
		Topic   string `json:"topic"`
		Message string `json:"message"`
		Website string `json:"website"` // a field humans do not see; bots fill it
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Website != "" {
		response.JSON(w, http.StatusOK, map[string]any{"received": true}, nil)
		return
	}
	email := strings.TrimSpace(in.Email)
	if !strings.Contains(email, "@") || !strings.Contains(email[strings.Index(email, "@"):], ".") || len(strings.TrimSpace(in.Message)) < 10 {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "a valid email and a message of at least 10 characters are required", nil)
		return
	}
	if err := h.svc.SaveContact(r.Context(), in.Name, email, in.Topic, in.Message, clientIP(r)); err != nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "could not save the message", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"received": true}, nil)
}

// ---------------------------------------------------------------------------
// middleware and helpers
// ---------------------------------------------------------------------------

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body", nil)
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		response.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", err.Error(), nil)
	case errors.Is(err, ErrLocked):
		response.Error(w, http.StatusTooManyRequests, "LOCKED", err.Error(), nil)
	case errors.Is(err, ErrChallenge):
		response.Error(w, http.StatusUnauthorized, "CHALLENGE_EXPIRED", err.Error(), nil)
	case errors.Is(err, ErrCode):
		response.Error(w, http.StatusUnauthorized, "INVALID_CODE", err.Error(), nil)
	case errors.Is(err, ErrWeakPassword):
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error(), nil)
	case errors.Is(err, ErrNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "NOT_CONFIGURED", err.Error(), nil)
	case errors.Is(err, ErrNoWorkspace):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "something went wrong", nil)
	}
}

// require resolves the bearer token to an administrator. An administrator who
// still holds their one-time password may only change it.
func (h *Handler) require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, sid, err := h.svc.Authenticate(r.Context(), bearer(r))
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "sign in required", nil)
			return
		}
		if a.MustChange {
			if p := r.URL.Path; !strings.HasSuffix(p, "/me") && !strings.HasSuffix(p, "/change-password") && !strings.HasSuffix(p, "/logout") {
				response.Error(w, http.StatusForbidden, "PASSWORD_CHANGE_REQUIRED", "change your password before continuing", nil)
				return
			}
		}
		ctx := context.WithValue(r.Context(), adminKey, a)
		ctx = context.WithValue(ctx, sessionKey, sid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) operator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !adminFrom(r.Context()).IsOperator() {
			fail(w, ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) audit1(r *http.Request, action, targetType, targetID string, detail map[string]any) {
	a := adminFrom(r.Context())
	h.svc.Audit(r.Context(), AuditEntry{AdminID: &a.ID, AdminEmail: a.Email, Action: action, TargetType: targetType, TargetID: targetID, Detail: detail, IP: clientIP(r)})
}

func intq(r *http.Request, k string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(k))
	return n
}

// ---------------------------------------------------------------------------
// sign-in
// ---------------------------------------------------------------------------

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !decode(w, r, &in) {
		return
	}
	c, err := h.svc.Login(r.Context(), in.Email, in.Password, clientIP(r), r.UserAgent())
	if err != nil {
		fail(w, err)
		return
	}
	response.JSON(w, http.StatusOK, c, nil)
}

func (h *Handler) enrolStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Challenge string `json:"challenge"`
	}
	if !decode(w, r, &in) {
		return
	}
	secret, url, err := h.svc.EnrolStart(r.Context(), in.Challenge)
	if err != nil {
		fail(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"secret": secret, "otpauth_url": url}, nil)
}

func (h *Handler) enrolConfirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, tok, exp, codes, err := h.svc.EnrolConfirm(r.Context(), in.Challenge, in.Code)
	if err != nil {
		fail(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp, "admin": a, "recovery_codes": codes}, nil)
}

func (h *Handler) mfaVerify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, tok, exp, err := h.svc.VerifyMFA(r.Context(), in.Challenge, in.Code)
	if err != nil {
		fail(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp, "admin": a}, nil)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, adminFrom(r.Context()), nil)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	h.svc.Logout(r.Context(), sessionFrom(r.Context()))
	h.audit1(r, "logout", "", "", nil)
	response.JSON(w, http.StatusOK, map[string]any{"ok": true}, nil)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ChangePassword(r.Context(), adminFrom(r.Context()), sessionFrom(r.Context()), in.Current, in.Next); err != nil {
		fail(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"ok": true}, nil)
}

// ---------------------------------------------------------------------------
// monitoring
// ---------------------------------------------------------------------------

func send(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	response.JSON(w, http.StatusOK, v, nil)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, h.svc.Overview(r.Context()), nil)
}

func (h *Handler) workspaces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := h.svc.Workspaces(r.Context(), q.Get("q"), q.Get("status"), q.Get("sort"), intq(r, "limit"), intq(r, "offset"))
	send(w, v, err)
}

func (h *Handler) workspace(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id", nil)
		return
	}
	v, err := h.svc.Workspace(r.Context(), id)
	if err == nil && v == nil {
		err = ErrNoWorkspace
	}
	if err == nil {
		// member emails are personal data: reading them is recorded
		h.audit1(r, "workspace.view", "workspace", id.String(), nil)
	}
	send(w, v, err)
}

func (h *Handler) users(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	v, err := h.svc.Users(r.Context(), q, intq(r, "limit"), intq(r, "offset"))
	if err == nil {
		h.audit1(r, "users.list", "", "", map[string]any{"query": q})
	}
	send(w, v, err)
}

func (h *Handler) billing(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Billing(r.Context())
	send(w, v, err)
}

func (h *Handler) ledger(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := h.svc.Ledger(r.Context(), q.Get("org_id"), q.Get("kind"), intq(r, "limit"), intq(r, "offset"))
	send(w, v, err)
}

func (h *Handler) ingestion(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Ingestion(r.Context())
	send(w, v, err)
}

func (h *Handler) usage(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Usage(r.Context())
	send(w, v, err)
}

func (h *Handler) security(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Security(r.Context())
	if err == nil {
		h.audit1(r, "security.view", "", "", nil) // sign-in events carry email addresses and IPs
	}
	send(w, v, err)
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Inbox(r.Context(), intq(r, "limit"), intq(r, "offset"))
	if err == nil {
		h.audit1(r, "inbox.view", "", "", nil)
	}
	send(w, v, err)
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.AuditList(r.Context(), r.URL.Query().Get("action"), intq(r, "limit"), intq(r, "offset"))
	send(w, v, err)
}

// ---------------------------------------------------------------------------
// actions
// ---------------------------------------------------------------------------

type actionBody struct {
	Reason    string `json:"reason"`
	TOTPCode  string `json:"totp_code"`
	Coins     int64  `json:"coins"`
	RequestID string `json:"request_id"`
}

// guard checks the written reason and re-checks the second factor.
func (h *Handler) guard(w http.ResponseWriter, r *http.Request, b *actionBody) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id", nil)
		return uuid.Nil, false
	}
	if !decode(w, r, b) {
		return uuid.Nil, false
	}
	b.Reason = strings.TrimSpace(b.Reason)
	if len(b.Reason) < 10 {
		response.Error(w, http.StatusBadRequest, "REASON_REQUIRED", "write a reason of at least 10 characters; it is kept in the audit", nil)
		return uuid.Nil, false
	}
	if err := h.svc.StepUp(r.Context(), adminFrom(r.Context()), b.TOTPCode); err != nil {
		fail(w, err)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) suspend(w http.ResponseWriter, r *http.Request) {
	var b actionBody
	id, ok := h.guard(w, r, &b)
	if !ok {
		return
	}
	err := h.svc.SetSuspended(r.Context(), id, true, b.Reason)
	if err == nil {
		h.audit1(r, "workspace.suspend", "workspace", id.String(), map[string]any{"reason": b.Reason})
	}
	send(w, map[string]any{"ok": true}, err)
}

func (h *Handler) reactivate(w http.ResponseWriter, r *http.Request) {
	var b actionBody
	id, ok := h.guard(w, r, &b)
	if !ok {
		return
	}
	err := h.svc.SetSuspended(r.Context(), id, false, b.Reason)
	if err == nil {
		h.audit1(r, "workspace.reactivate", "workspace", id.String(), map[string]any{"reason": b.Reason})
	}
	send(w, map[string]any{"ok": true}, err)
}

func (h *Handler) grant(w http.ResponseWriter, r *http.Request) {
	var b actionBody
	id, ok := h.guard(w, r, &b)
	if !ok {
		return
	}
	key := b.RequestID
	if key == "" {
		key = uuid.NewString()
	}
	err := h.svc.GrantCoins(r.Context(), id, b.Coins, b.Reason, adminFrom(r.Context()).Email, key)
	if err == nil {
		h.audit1(r, "coins.grant", "workspace", id.String(), map[string]any{"coins": b.Coins, "reason": b.Reason})
	}
	send(w, map[string]any{"ok": true}, err)
}

func (h *Handler) handled(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id", nil)
		return
	}
	done, err := h.svc.MarkHandled(r.Context(), id, adminFrom(r.Context()).Email)
	if err == nil {
		h.audit1(r, "inbox.handled", "contact_message", id.String(), nil)
	}
	send(w, map[string]any{"ok": done}, err)
}
