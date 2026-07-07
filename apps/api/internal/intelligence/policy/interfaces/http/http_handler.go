package http

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/intelligence/policy/administration"
	"company-brain/api/internal/intelligence/policy/domain"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type PolicyHandler struct {
	pap *administration.PolicyAdministrationPoint
}

func NewPolicyHandler(pap *administration.PolicyAdministrationPoint) *PolicyHandler {
	return &PolicyHandler{pap: pap}
}

func (h *PolicyHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListPolicies)
	r.Post("/", h.CreatePolicy)
}

func (h *PolicyHandler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001") // Mock org context
	list, err := h.pap.ListActivePolicies(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, list, nil)
}

func (h *PolicyHandler) CreatePolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string `json:"name"`
		Version       string `json:"version"`
		PolicyType    string `json:"policy_type"`
		RiskThreshold int    `json:"risk_threshold"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	p := &domain.Policy{
		ID:            uuid.New(),
		OrgID:         orgID,
		Name:          req.Name,
		Version:       req.Version,
		Status:        "Published",
		PolicyType:    req.PolicyType,
		RiskThreshold: req.RiskThreshold,
	}

	if err := h.pap.CreatePolicy(r.Context(), p); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, p, nil)
}
