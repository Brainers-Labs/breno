package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
)

type AuthHandler struct {
	authSvc *platform.AuthService
}

func NewAuthHandler(authSvc *platform.AuthService) *AuthHandler {
	return &AuthHandler{authSvc: authSvc}
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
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
