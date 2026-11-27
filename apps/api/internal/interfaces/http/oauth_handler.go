package http

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// OAuthHandler exposes Breno's OAuth 2.1 authorization server for remote MCP
// clients (Claude.ai / Claude Desktop custom connectors, ChatGPT connectors).
//
// Public, API-root routes (no session): the RFC 9728 / RFC 8414 metadata,
// RFC 7591 registration, /oauth/authorize, /oauth/token, /oauth/revoke.
// Session routes under /api/v1/oauth back the web consent screen and the
// "Apps you've authorized" list; the web BFF calls them with the session.
type OAuthHandler struct {
	svc *platform.OAuthService
}

func NewOAuthHandler(svc *platform.OAuthService) *OAuthHandler {
	return &OAuthHandler{svc: svc}
}

const oauthMaxBody = 64 << 10

func oauthJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func oauthError(w http.ResponseWriter, e *platform.OAuthError) {
	status := e.Status
	if status == 0 {
		status = http.StatusBadRequest
	}
	oauthJSON(w, status, map[string]string{"error": e.Code, "error_description": e.Description})
}

/* ----------------------------------------------------------- metadata */

func (h *OAuthHandler) metadata(w http.ResponseWriter, doc map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_ = json.NewEncoder(w).Encode(doc)
}

// ProtectedResourceMetadata serves RFC 9728 metadata at both
// /.well-known/oauth-protected-resource and its path-suffixed form
// (/.well-known/oauth-protected-resource/mcp), which MCP clients try first.
func (h *OAuthHandler) ProtectedResourceMetadata(w http.ResponseWriter, r *http.Request) {
	h.metadata(w, h.svc.ProtectedResourceMetadata())
}

// AuthorizationServerMetadata serves RFC 8414 metadata.
func (h *OAuthHandler) AuthorizationServerMetadata(w http.ResponseWriter, r *http.Request) {
	h.metadata(w, h.svc.AuthorizationServerMetadata())
}

/* --------------------------------------------------------- registration */

// Register is RFC 7591 dynamic client registration.
func (h *OAuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req platform.ClientRegistrationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, oauthMaxBody)).Decode(&req); err != nil {
		oauthJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_client_metadata", "error_description": "body must be a JSON client metadata document"})
		return
	}
	resp, oe := h.svc.RegisterClient(r.Context(), req)
	if oe != nil {
		oauthError(w, oe)
		return
	}
	oauthJSON(w, http.StatusCreated, resp)
}

/* -------------------------------------------------------- authorization */

// Authorize validates the request and sends the browser to the web consent
// screen (which handles sign-in first when there is no Breno session).
func (h *OAuthHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	out := h.svc.StartAuthorization(r.Context(), r.URL.Query())
	switch {
	case out.ConsentURL != "":
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, out.ConsentURL, http.StatusFound)
	case out.ErrorRedirect != "":
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, out.ErrorRedirect, http.StatusFound)
	default:
		renderOAuthErrorPage(w, out.DisplayError)
	}
}

// renderOAuthErrorPage is shown when the client or its redirect_uri can't be
// trusted, so the error must not be redirected anywhere.
func renderOAuthErrorPage(w http.ResponseWriter, e *platform.OAuthError) {
	if e == nil {
		e = &platform.OAuthError{Code: "server_error", Description: "Something went wrong.", Status: 500}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.WriteHeader(e.Status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Breno · Can't connect</title>
<style>body{margin:0;font-family:system-ui,sans-serif;background:#FFFDF7;color:#18181B;display:flex;min-height:100vh;align-items:center;justify-content:center;padding:16px}main{max-width:440px;border:1px solid #E4E4E7;border-radius:14px;background:#fff;padding:24px}h1{font-size:18px;margin:0 0 8px}p{font-size:14px;line-height:1.5;color:#52525B;margin:0}code{font-size:12px;color:#71717A}@media (prefers-color-scheme:dark){body{background:#09090B;color:#FAFAFA}main{background:#18181B;border-color:#27272A}p{color:#A1A1AA}}</style></head>
<body><main><h1>This app can't connect to Breno</h1><p>` + html.EscapeString(e.Description) + `</p><p style="margin-top:12px"><code>` + html.EscapeString(e.Code) + `</code></p></main></body></html>`))
}

/* ---------------------------------------------------------------- token */

// clientCredentials reads client_secret_basic or client_secret_post / none.
func clientCredentials(r *http.Request) (id, secret string, basic bool) {
	if u, p, ok := r.BasicAuth(); ok {
		uid, err1 := url.QueryUnescape(u)
		pw, err2 := url.QueryUnescape(p)
		if err1 == nil && err2 == nil {
			return uid, pw, true
		}
		return u, p, true
	}
	return r.PostFormValue("client_id"), r.PostFormValue("client_secret"), false
}

func parseOAuthForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, oauthMaxBody)
	if err := r.ParseForm(); err != nil {
		oauthJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request", "error_description": "body must be application/x-www-form-urlencoded"})
		return false
	}
	return true
}

// Token is the OAuth token endpoint (authorization_code, refresh_token).
func (h *OAuthHandler) Token(w http.ResponseWriter, r *http.Request) {
	if !parseOAuthForm(w, r) {
		return
	}
	id, secret, basic := clientCredentials(r)
	_, redirectPresent := r.PostForm["redirect_uri"]
	resp, oe := h.svc.Token(r.Context(), platform.TokenRequest{
		GrantType:          r.PostFormValue("grant_type"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		ClientID:           id,
		ClientSecret:       secret,
		Code:               r.PostFormValue("code"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		RedirectURI:        r.PostFormValue("redirect_uri"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		RedirectURIPresent: redirectPresent,
		CodeVerifier:       r.PostFormValue("code_verifier"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		RefreshToken:       r.PostFormValue("refresh_token"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		Resource:           r.PostFormValue("resource"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		Scope:              r.PostFormValue("scope"), // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
	})
	if oe != nil {
		if oe.Code == "invalid_client" && basic {
			w.Header().Set("WWW-Authenticate", `Basic realm="breno"`)
		}
		oauthError(w, oe)
		return
	}
	oauthJSON(w, http.StatusOK, resp)
}

// Revoke is RFC 7009 token revocation.
func (h *OAuthHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	if !parseOAuthForm(w, r) {
		return
	}
	id, secret, _ := clientCredentials(r)
	if oe := h.svc.Revoke(r.Context(), id, secret, r.PostFormValue("token")); oe != nil { // #nosec G120 -- parseOAuthForm wraps the body in MaxBytesReader
		oauthError(w, oe)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

/* ------------------------------------------------- session (web consent) */

// GetConsent returns the pending request for the consent screen and a fresh
// nonce the decision must echo.
func (h *OAuthHandler) GetConsent(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	cr, err := h.svc.GetConsentRequest(r.Context(), r.URL.Query().Get("request"), id.UserID)
	if err != nil {
		if errors.Is(err, platform.ErrOAuthRequestNotFound) {
			response.Error(w, http.StatusNotFound, "OAUTH_REQUEST_NOT_FOUND", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load the authorization request", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, http.StatusOK, cr, nil)
}

type consentDecisionRequest struct {
	Request string   `json:"request"`
	Approve bool     `json:"approve"`
	Nonce   string   `json:"nonce"`
	OrgID   string   `json:"org_id"`
	Scopes  []string `json:"scopes"`
}

// DecideConsent records Approve / Deny and returns the URL to send the
// browser to (the client's redirect_uri with a code or an error).
func (h *OAuthHandler) DecideConsent(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req consentDecisionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, oauthMaxBody)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid consent payload", nil)
		return
	}
	d := platform.ConsentDecision{Approve: req.Approve, Nonce: req.Nonce, Scopes: req.Scopes}
	if req.Approve {
		orgID, err := uuid.Parse(strings.TrimSpace(req.OrgID))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "choose a workspace", nil)
			return
		}
		d.OrgID = orgID
	}
	to, err := h.svc.Decide(r.Context(), req.Request, id.UserID, d)
	if err != nil {
		switch {
		case errors.Is(err, platform.ErrOAuthRequestNotFound):
			response.Error(w, http.StatusNotFound, "OAUTH_REQUEST_NOT_FOUND", err.Error(), nil)
		case errors.Is(err, platform.ErrOAuthBadNonce):
			response.Error(w, http.StatusForbidden, "OAUTH_CONSENT_CHECK_FAILED", err.Error(), nil)
		case errors.Is(err, platform.ErrOAuthNoScopes):
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		case errors.Is(err, platform.ErrOAuthNotMember):
			response.Error(w, http.StatusForbidden, "NOT_A_MEMBER", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not record your decision", nil)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, http.StatusOK, map[string]string{"redirect_to": to}, nil)
}

// ListGrants returns the apps the caller has authorized.
func (h *OAuthHandler) ListGrants(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	grants, err := h.svc.ListGrants(r.Context(), id.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list authorized apps", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"grants": grants}, nil)
}

// RevokeGrant disconnects one authorized app immediately.
func (h *OAuthHandler) RevokeGrant(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	grantID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid id", nil)
		return
	}
	if err := h.svc.RevokeUserGrant(r.Context(), id.UserID, grantID); err != nil {
		if errors.Is(err, platform.ErrOAuthGrantNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "authorized app not found", nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not revoke", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"revoked": true}, nil)
}
