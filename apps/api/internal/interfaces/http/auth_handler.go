package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// authService is the slice of platform.AuthService the HTTP layer needs.
type authService interface {
	Login(ctx context.Context, email, password, device, browser, os, ip, country string) (*platform.LoginResult, error)
	Register(ctx context.Context, email, name, password, workspaceName, plan, device, browser, os, ip, country string) (*platform.LoginResult, error)
	LoginWithOIDC(ctx context.Context, rawIDToken, device, browser, osName, ip, country string) (*platform.LoginResult, error)
	LoginOrRegisterWithGoogle(ctx context.Context, rawIDToken, device, browser, osName, ip, country string) (*platform.LoginResult, error)
	LoginOrRegisterWithGitHub(ctx context.Context, code, device, browser, osName, ip, country string) (*platform.LoginResult, error)
	Refresh(ctx context.Context, refreshToken, device, browser, os, ip, country string) (*platform.LoginResult, error)
	VerifyMFA(ctx context.Context, token, code string) (*platform.LoginResult, error)
	RequestPasswordReset(ctx context.Context, email, ip, device string) error
	ResetPassword(ctx context.Context, rawToken, newPassword string) error
	VerifyEmail(ctx context.Context, rawToken string) error
	ResendVerification(ctx context.Context, userID uuid.UUID) error
	ListMyOrganizations(ctx context.Context, userID uuid.UUID) ([]platform.OrgSummary, error)
	CreateOrganizationForUser(ctx context.Context, userID uuid.UUID, name, plan, device, browser, os, ip, country string) (*platform.LoginResult, error)
	SwitchOrganization(ctx context.Context, userID, targetOrgID uuid.UUID, device, browser, os, ip, country string) (*platform.LoginResult, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error
	OIDCFrontChannelConfig() *platform.OIDCFrontChannel
	GoogleFrontChannelConfig() *platform.OIDCFrontChannel
	GitHubClientID() string
}

type AuthHandler struct {
	authSvc authService
}

func NewAuthHandler(authSvc authService) *AuthHandler {
	return &AuthHandler{authSvc: authSvc}
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// VerifyMFA finishes a two-factor password sign-in.
func (h *AuthHandler) VerifyMFA(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MFAToken string `json:"mfa_token"`
		Code     string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.MFAToken == "" || req.Code == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "mfa_token and code are required", nil)
		return
	}
	result, err := h.authSvc.VerifyMFA(r.Context(), req.MFAToken, req.Code)
	if err != nil {
		switch {
		case errors.Is(err, platform.ErrMFACode):
			response.Error(w, http.StatusUnauthorized, "MFA_CODE_INVALID", err.Error(), nil)
		case errors.Is(err, platform.ErrMFAChallenge):
			response.Error(w, http.StatusUnauthorized, "MFA_CHALLENGE_EXPIRED", err.Error(), nil)
		case errors.Is(err, platform.ErrMFAUnavailable):
			response.Error(w, http.StatusServiceUnavailable, "MFA_UNAVAILABLE", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "INTERNAL", "couldn't finish signing in", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid credentials format", nil)
		return
	}

	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	browser := "Chrome"
	if strings.Contains(device, "Firefox") {
		browser = "Firefox"
	} else if strings.Contains(device, "Safari") && !strings.Contains(device, "Chrome") {
		browser = "Safari"
	}
	os := "Mac OS"
	if strings.Contains(device, "Windows") {
		os = "Windows"
	} else if strings.Contains(device, "Linux") {
		os = "Linux"
	}

	result, err := h.authSvc.Login(r.Context(), req.Email, req.Password, device, browser, os, ip, "United States")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "AUTHENTICATION_FAILED", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, result, nil)
}

type RegisterRequest struct {
	Email         string `json:"email"`
	Name          string `json:"name"`
	Password      string `json:"password"`
	WorkspaceName string `json:"workspace_name"`
	// OrganizationName is the pre-075 name for WorkspaceName.
	OrganizationName string `json:"organization_name"`
	// Plan is optional: solo (default) | team | organization | enterprise.
	Plan string `json:"plan"`
}

// Register performs self-serve signup: the user plus their first workspace
// (which they own), returning a session so the client is immediately logged
// in. There is one product — no edition to choose.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid registration payload", nil)
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Name = strings.TrimSpace(req.Name)
	if req.Email == "" || !strings.Contains(req.Email, "@") {
		response.Error(w, http.StatusBadRequest, "INVALID_EMAIL", "a valid email is required", nil)
		return
	}
	if len(req.Password) < 8 {
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", "password must be at least 8 characters", nil)
		return
	}
	if req.Name == "" {
		req.Name = req.Email
	}

	workspaceName := strings.TrimSpace(req.WorkspaceName)
	if workspaceName == "" {
		workspaceName = strings.TrimSpace(req.OrganizationName)
	}
	if _, err := platform.NormalizePlan(req.Plan); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PLAN", "plan must be solo, team, organization or enterprise", nil)
		return
	}

	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	result, err := h.authSvc.Register(r.Context(), req.Email, req.Name, req.Password, workspaceName, req.Plan, device, "", "", ip, "")
	if err != nil {
		if errors.Is(err, platform.ErrEmailTaken) {
			response.Error(w, http.StatusConflict, "EMAIL_TAKEN", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "REGISTRATION_FAILED", "could not complete registration", nil)
		return
	}

	response.JSON(w, http.StatusCreated, result, nil)
}

// OIDCConfig serves the public SSO configuration (issuer, client id,
// authorization endpoint) the login page needs to start the front-channel
// flow. enabled:false when SSO is not configured — nothing here is secret.
func (h *AuthHandler) OIDCConfig(w http.ResponseWriter, r *http.Request) {
	cfg := h.authSvc.OIDCFrontChannelConfig()
	if cfg == nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"enabled": false}, nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"enabled":                true,
		"issuer":                 cfg.Issuer,
		"client_id":              cfg.ClientID,
		"authorization_endpoint": cfg.AuthorizationEndpoint,
	}, nil)
}

// OIDCLoginRequest carries an ID token obtained by the client from the
// configured identity provider (front-channel auth-code flow completed in
// the browser).
type OIDCLoginRequest struct {
	IDToken string `json:"id_token"`
}

// LoginOIDC exchanges a verified SSO ID token for a BrainersOS session.
func (h *AuthHandler) LoginOIDC(w http.ResponseWriter, r *http.Request) {
	var req OIDCLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IDToken == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "missing id_token", nil)
		return
	}

	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	result, err := h.authSvc.LoginWithOIDC(r.Context(), req.IDToken, device, "", "", ip, "")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "AUTHENTICATION_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}

type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// ForgotPassword issues a single-use reset token. It always returns 200 to
// avoid revealing whether an email is registered.
func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Email) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "email is required", nil)
		return
	}
	_ = h.authSvc.RequestPasswordReset(r.Context(), req.Email, r.RemoteAddr, r.Header.Get("User-Agent"))
	response.JSON(w, http.StatusOK, map[string]string{"message": "If the email is registered, a reset link has been sent."}, nil)
}

type ResetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// ResetPassword consumes a reset token and sets a new password.
func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "token is required", nil)
		return
	}
	if len(req.Password) < 8 {
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", "password must be at least 8 characters", nil)
		return
	}
	if err := h.authSvc.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		if errors.Is(err, platform.ErrInvalidResetToken) {
			response.Error(w, http.StatusBadRequest, "INVALID_TOKEN", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "RESET_FAILED", "could not reset password", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Password updated. Please sign in."}, nil)
}

type VerifyEmailRequest struct {
	Token string `json:"token"`
}

// VerifyEmail consumes a one-click verification token. Public: the token
// itself is the credential, so this works even without an active session
// (e.g. the link opened on a different device than the one registered on).
func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req VerifyEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "token is required", nil)
		return
	}
	if err := h.authSvc.VerifyEmail(r.Context(), req.Token); err != nil {
		if errors.Is(err, platform.ErrInvalidVerificationToken) {
			response.Error(w, http.StatusBadRequest, "INVALID_TOKEN", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "VERIFICATION_FAILED", "could not verify email", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Email verified."}, nil)
}

// ResendVerification re-issues a verification link for the authenticated
// but unverified caller.
func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if err := h.authSvc.ResendVerification(r.Context(), reqCtx.Identity.UserID); err != nil {
		response.Error(w, http.StatusInternalServerError, "RESEND_FAILED", "could not resend verification email", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Verification email sent."}, nil)
}

// GoogleConfig serves the public config the login page needs to start
// "Continue with Google" (same shape as OIDCConfig, separate endpoint since
// this is a distinct, self-serve-provisioning flow from enterprise SSO).
func (h *AuthHandler) GoogleConfig(w http.ResponseWriter, r *http.Request) {
	cfg := h.authSvc.GoogleFrontChannelConfig()
	if cfg == nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"enabled": false}, nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"enabled":                true,
		"client_id":              cfg.ClientID,
		"authorization_endpoint": cfg.AuthorizationEndpoint,
	}, nil)
}

// GoogleLogin exchanges a verified Google ID token for a session, creating a
// personal account on the first sign-in from a given identity.
func (h *AuthHandler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	var req OIDCLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IDToken == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "missing id_token", nil)
		return
	}
	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	result, err := h.authSvc.LoginOrRegisterWithGoogle(r.Context(), req.IDToken, device, "", "", ip, "")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "AUTHENTICATION_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}

// GitHubConfig serves the public GitHub OAuth App client ID the login page
// needs to build the authorize-redirect URL. The client secret never leaves
// the backend.
func (h *AuthHandler) GitHubConfig(w http.ResponseWriter, r *http.Request) {
	clientID := h.authSvc.GitHubClientID()
	if clientID == "" {
		response.JSON(w, http.StatusOK, map[string]interface{}{"enabled": false}, nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"enabled": true, "client_id": clientID}, nil)
}

type GitHubLoginRequest struct {
	Code string `json:"code"`
}

// GitHubLogin exchanges an OAuth authorization code (server-side, using the
// client secret) for a session, creating a personal account on the first
// sign-in from a given identity.
func (h *AuthHandler) GitHubLogin(w http.ResponseWriter, r *http.Request) {
	var req GitHubLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "missing code", nil)
		return
	}
	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	result, err := h.authSvc.LoginOrRegisterWithGitHub(r.Context(), req.Code, device, "", "", ip, "")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "AUTHENTICATION_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid refresh token payload", nil)
		return
	}

	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr

	result, err := h.authSvc.Refresh(r.Context(), req.RefreshToken, device, "Chrome", "Mac OS", ip, "United States")
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "REFRESH_FAILED", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, result, nil)
}

// ListOrganizations returns every organization the authenticated user belongs
// to, with their per-org role and which is active — the data behind the org
// switcher.
func (h *AuthHandler) ListOrganizations(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	orgs, err := h.authSvc.ListMyOrganizations(r.Context(), reqCtx.Identity.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list organizations", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"organizations": orgs}, nil)
}

type CreateOrganizationRequest struct {
	Name string `json:"name"`
	Plan string `json:"plan"`
}

// CreateOrganization creates another workspace for the authenticated user and
// switches them into it as its owner, returning a fresh session.
func (h *AuthHandler) CreateOrganization(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req CreateOrganizationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid organization payload", nil)
		return
	}
	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	if _, err := platform.NormalizePlan(req.Plan); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PLAN", "plan must be solo, team, organization or enterprise", nil)
		return
	}
	result, err := h.authSvc.CreateOrganizationForUser(r.Context(), reqCtx.Identity.UserID, req.Name, req.Plan, device, "", "", ip, "United States")
	if err != nil {
		if errors.Is(err, platform.ErrOrgNameRequired) {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "ORG_CREATE_FAILED", "could not create organization", nil)
		return
	}
	response.JSON(w, http.StatusCreated, result, nil)
}

type SwitchOrgRequest struct {
	OrgID string `json:"org_id"`
}

// SwitchOrganization re-issues the session for another org the user belongs to.
// A non-member target is a 403 — membership is verified server-side, not trusted
// from the client.
func (h *AuthHandler) SwitchOrganization(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req SwitchOrgRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	targetOrgID, err := uuid.Parse(strings.TrimSpace(req.OrgID))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "a valid org_id is required", nil)
		return
	}
	device := r.Header.Get("User-Agent")
	ip := r.RemoteAddr
	result, err := h.authSvc.SwitchOrganization(r.Context(), reqCtx.Identity.UserID, targetOrgID, device, "", "", ip, "United States")
	if err != nil {
		if errors.Is(err, platform.ErrNotAMember) {
			response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "SWITCH_FAILED", "could not switch organization", nil)
		return
	}
	response.JSON(w, http.StatusOK, result, nil)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "User identity unauthenticated", nil)
		return
	}

	err := h.authSvc.Logout(r.Context(), reqCtx.Identity.SessionID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to revoke active token session", nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}
