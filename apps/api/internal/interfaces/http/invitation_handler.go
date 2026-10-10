package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type InvitationHandler struct {
	svc *platform.InvitationService
}

func NewInvitationHandler(svc *platform.InvitationService) *InvitationHandler {
	return &InvitationHandler{svc: svc}
}

func identity(r *http.Request) *types.Identity {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil {
		return nil
	}
	return reqCtx.Identity
}

type createInvitationRequest struct {
	InviteType string `json:"invite_type"` // "email" | "link"
	Email      string `json:"email"`
	Role       string `json:"role"`
}

// CreateInvitation (admin, org from session): issue an email or link invite.
func (h *InvitationHandler) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req createInvitationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid invitation payload", nil)
		return
	}
	inv, err := h.svc.CreateInvitation(r.Context(), id.OrganizationID, id.UserID, req.InviteType, req.Email, req.Role)
	if err != nil {
		switch {
		case errors.Is(err, platform.ErrInvitationBadRequest):
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invite_type must be email or link, and email invites need a valid address", nil)
		case errors.Is(err, platform.ErrAlreadyMember):
			response.Error(w, http.StatusConflict, "ALREADY_MEMBER", err.Error(), nil)
		case errors.Is(err, platform.ErrInvalidRole):
			response.Error(w, http.StatusBadRequest, "INVALID_ROLE", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "INVITE_FAILED", "could not create invitation", nil)
		}
		return
	}
	response.JSON(w, http.StatusCreated, inv, nil)
}

// ListInvitations (admin): outstanding invites + join requests for the org.
func (h *InvitationHandler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	invs, err := h.svc.ListInvitations(r.Context(), id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list invitations", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"invitations": invs}, nil)
}

// ApproveRequest (admin): approve a link-invite join request into a membership.
func (h *InvitationHandler) ApproveRequest(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	inviteID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid invitation id", nil)
		return
	}
	if err := h.svc.ApproveRequest(r.Context(), id.OrganizationID, inviteID); err != nil {
		if errors.Is(err, platform.ErrInvitationNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "APPROVE_FAILED", "could not approve request", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"approved": true}, nil)
}

// RevokeInvitation (admin): cancel an outstanding invite/request.
func (h *InvitationHandler) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	inviteID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid invitation id", nil)
		return
	}
	if err := h.svc.RevokeInvitation(r.Context(), id.OrganizationID, inviteID); err != nil {
		if errors.Is(err, platform.ErrInvitationNotFound) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "REVOKE_FAILED", "could not revoke invitation", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"revoked": true}, nil)
}

// PreviewInvitation (authenticated): show org/role behind a token.
func (h *InvitationHandler) PreviewInvitation(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	preview, err := h.svc.PreviewInvitation(r.Context(), token)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, preview, nil)
}

// AcceptInvitation (authenticated): accept an email invite as its addressee.
func (h *InvitationHandler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	token := chi.URLParam(r, "token")
	orgID, err := h.svc.AcceptInvitation(r.Context(), token, id.UserID)
	if err != nil {
		switch {
		case errors.Is(err, platform.ErrInvitationEmailMismatch):
			response.Error(w, http.StatusForbidden, "EMAIL_MISMATCH", err.Error(), nil)
		case errors.Is(err, platform.ErrInvitationWrongType):
			response.Error(w, http.StatusBadRequest, "WRONG_TYPE", "this is a link invitation; request to join instead", nil)
		case errors.Is(err, platform.ErrInvitationNotFound):
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "ACCEPT_FAILED", "could not accept invitation", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"org_id": orgID.String(), "status": "accepted"}, nil)
}

// RequestToJoin (authenticated): request to join via a link invite.
func (h *InvitationHandler) RequestToJoin(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	token := chi.URLParam(r, "token")
	orgID, err := h.svc.RequestToJoin(r.Context(), token, id.UserID)
	if err != nil {
		switch {
		case errors.Is(err, platform.ErrAlreadyMember):
			response.Error(w, http.StatusConflict, "ALREADY_MEMBER", err.Error(), nil)
		case errors.Is(err, platform.ErrInvitationWrongType):
			response.Error(w, http.StatusBadRequest, "WRONG_TYPE", "this is an email invitation; accept it instead", nil)
		case errors.Is(err, platform.ErrInvitationNotFound):
			response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "REQUEST_FAILED", "could not request to join", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"org_id": orgID.String(), "status": "requested"}, nil)
}
