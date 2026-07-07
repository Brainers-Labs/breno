package http

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/application/platform"
	"github.com/go-chi/chi/v5"
)

// SCIMHandler implements the SCIM 2.0 /Users provisioning surface an
// enterprise IdP (Okta, Entra ID) drives. Every route is org-scoped via the
// authenticated identity and gated behind users:write.
type SCIMHandler struct {
	users *platform.UserService
}

func NewSCIMHandler(users *platform.UserService) *SCIMHandler {
	return &SCIMHandler{users: users}
}

func (h *SCIMHandler) scimError(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:Error"},
		"detail":  detail,
		"status":  status,
	})
}

func (h *SCIMHandler) scimJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// CreateUser provisions (or reactivates) a user in the caller's org.
func (h *SCIMHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		h.scimError(w, http.StatusUnauthorized, "missing tenant identity")
		return
	}
	orgUUID, actorUUID := mustParseOrg(orgID, r)

	var in platform.SCIMUser
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		h.scimError(w, http.StatusBadRequest, "invalid SCIM payload")
		return
	}
	email := platform.SCIMEmailForCreate(&in)
	if email == "" {
		h.scimError(w, http.StatusBadRequest, "userName or a primary email is required")
		return
	}

	// Idempotent: if the identity already exists, return it (SCIM 409/200).
	if existing, err := h.users.GetUserByEmail(r.Context(), email, orgUUID); err == nil && existing != nil {
		h.scimJSON(w, http.StatusConflict, platform.ToSCIMUser(existing))
		return
	}

	created, err := h.users.InviteUser(r.Context(), email, in.Name.Formatted, "Standard User", orgUUID, actorUUID)
	if err != nil {
		h.scimError(w, http.StatusInternalServerError, "failed to provision user")
		return
	}
	h.scimJSON(w, http.StatusCreated, platform.ToSCIMUser(created))
}

// GetUser returns a provisioned user by id.
func (h *SCIMHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		h.scimError(w, http.StatusUnauthorized, "missing tenant identity")
		return
	}
	orgUUID, _ := mustParseOrg(orgID, r)

	userID, err := platform.ParseSCIMID(chi.URLParam(r, "id"))
	if err != nil {
		h.scimError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	u, err := h.users.GetUser(r.Context(), userID, orgUUID)
	if err != nil || u == nil {
		h.scimError(w, http.StatusNotFound, "user not found")
		return
	}
	h.scimJSON(w, http.StatusOK, platform.ToSCIMUser(u))
}

// ListUsers returns the org's users as a SCIM ListResponse.
func (h *SCIMHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		h.scimError(w, http.StatusUnauthorized, "missing tenant identity")
		return
	}
	orgUUID, _ := mustParseOrg(orgID, r)

	users, err := h.users.ListUsers(r.Context(), orgUUID)
	if err != nil {
		h.scimError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	h.scimJSON(w, http.StatusOK, platform.ToSCIMList(users))
}

// PatchUser applies a SCIM PatchOp; the enterprise deprovisioning path is
// replace active=false.
func (h *SCIMHandler) PatchUser(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		h.scimError(w, http.StatusUnauthorized, "missing tenant identity")
		return
	}
	orgUUID, _ := mustParseOrg(orgID, r)

	userID, err := platform.ParseSCIMID(chi.URLParam(r, "id"))
	if err != nil {
		h.scimError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var op platform.SCIMPatchOp
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		h.scimError(w, http.StatusBadRequest, "invalid patch payload")
		return
	}
	if active, addressed := platform.PatchSetsActive(&op); addressed {
		if err := h.users.SetActive(r.Context(), userID, orgUUID, active); err != nil {
			h.scimError(w, http.StatusNotFound, "user not found")
			return
		}
	}
	u, err := h.users.GetUser(r.Context(), userID, orgUUID)
	if err != nil || u == nil {
		h.scimError(w, http.StatusNotFound, "user not found")
		return
	}
	h.scimJSON(w, http.StatusOK, platform.ToSCIMUser(u))
}

// DeleteUser deprovisions (soft-deletes) a user.
func (h *SCIMHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		h.scimError(w, http.StatusUnauthorized, "missing tenant identity")
		return
	}
	orgUUID, actorUUID := mustParseOrg(orgID, r)

	userID, err := platform.ParseSCIMID(chi.URLParam(r, "id"))
	if err != nil {
		h.scimError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if err := h.users.DeleteUser(r.Context(), userID, orgUUID, actorUUID); err != nil {
		h.scimError(w, http.StatusNotFound, "user not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SCIMHandler) RegisterRoutes(r chi.Router) {
	r.Post("/Users", h.CreateUser)
	r.Get("/Users", h.ListUsers)
	r.Get("/Users/{id}", h.GetUser)
	r.Patch("/Users/{id}", h.PatchUser)
	r.Delete("/Users/{id}", h.DeleteUser)
}
