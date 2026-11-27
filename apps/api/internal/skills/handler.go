package skills

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /skills.
type Handler struct {
	svc     *Service
	teacher *Teacher
}

func NewHandler(svc *Service, teacher *Teacher) *Handler { return &Handler{svc: svc, teacher: teacher} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Post("/teach", h.Teach)
	r.Get("/teach/{session}", h.TeachSession)
	r.Get("/library", h.Library)
	r.Get("/library/{key}", h.LibraryEntry)
	r.Post("/library/{key}/install", h.InstallLibrary)
	r.Post("/toolkits/{key}/install", h.InstallToolkit)
	r.Get("/{id}", h.Get)
	r.Get("/{id}/versions", h.Versions)
	r.Post("/{id}/drafts", h.DraftNext)
	r.Post("/{id}/versions/{version}/approve", h.review(true))
	r.Post("/{id}/versions/{version}/reject", h.review(false))
	r.Post("/{id}/versions/{version}/restore", h.Restore)
	r.Post("/{id}/validate", h.Validate)
	r.Post("/{id}/archive", h.archive(true))
	r.Post("/{id}/unarchive", h.archive(false))
}

func actor(w http.ResponseWriter, r *http.Request) (Actor, bool) {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return Actor{}, false
	}
	a := Actor{OrgID: rc.Identity.OrganizationID, UserID: rc.Identity.UserID}
	if len(rc.Identity.Roles) > 0 {
		a.Role = rc.Identity.Roles[0].Name
	}
	return a, true
}

func params(w http.ResponseWriter, r *http.Request, withVersion bool) (uuid.UUID, int, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid skill id", nil)
		return uuid.Nil, 0, false
	}
	if !withVersion {
		return id, 0, true
	}
	v, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || v < 1 {
		response.Error(w, http.StatusBadRequest, "INVALID_VERSION", "invalid version", nil)
		return uuid.Nil, 0, false
	}
	return id, v, true
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrViewer):
		response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrNameTaken):
		response.Error(w, http.StatusConflict, "NAME_TAKEN", err.Error(), nil)
	case errors.Is(err, ErrNotCandidate), errors.Is(err, ErrNotApprovable):
		response.Error(w, http.StatusConflict, "WRONG_STATE", err.Error(), nil)
	case errors.Is(err, ErrTeachUnavailable):
		response.Error(w, http.StatusServiceUnavailable, "TEACH_UNAVAILABLE", err.Error(), nil)
	case errors.Is(err, ErrNoDemonstration):
		response.Error(w, http.StatusBadRequest, "INVALID_SKILL", err.Error(), nil)
	case errors.Is(err, ErrInvalid):
		response.Error(w, http.StatusBadRequest, "INVALID_SKILL", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL", "something went wrong", nil)
	}
}

type listView struct {
	Skills    []*Skill `json:"skills"`
	CanReview bool     `json:"can_review"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	skills, err := h.svc.List(r.Context(), a.OrgID, r.URL.Query().Get("include_archived") == "true")
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, listView{skills, a.canReview()}, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, _, ok := params(w, r, false)
	if !ok {
		return
	}
	s, err := h.svc.Get(r.Context(), a.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, s, nil)
}

func (h *Handler) Versions(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, _, ok := params(w, r, false)
	if !ok {
		return
	}
	vs, err := h.svc.Versions(r.Context(), a.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, vs, nil)
}

func decodeDraft(w http.ResponseWriter, r *http.Request) (DraftInput, bool) {
	var in DraftInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
		return in, false
	}
	return in, true
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	in, ok := decodeDraft(w, r)
	if !ok {
		return
	}
	s, err := h.svc.Draft(r.Context(), a, nil, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, s, nil)
}

func (h *Handler) DraftNext(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, _, ok := params(w, r, false)
	if !ok {
		return
	}
	in, ok := decodeDraft(w, r)
	if !ok {
		return
	}
	s, err := h.svc.Draft(r.Context(), a, &id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, s, nil)
}

func (h *Handler) review(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		id, v, ok := params(w, r, true)
		if !ok {
			return
		}
		var in struct {
			Note string `json:"note"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in)
		s, err := h.svc.Review(r.Context(), a, id, v, approve, in.Note)
		if err != nil {
			writeErr(w, err)
			return
		}
		response.JSON(w, http.StatusOK, s, nil)
	}
}

func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, v, ok := params(w, r, true)
	if !ok {
		return
	}
	s, err := h.svc.Restore(r.Context(), a, id, v)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, s, nil)
}

func (h *Handler) Validate(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, _, ok := params(w, r, false)
	if !ok {
		return
	}
	s, err := h.svc.Validate(r.Context(), a, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, s, nil)
}

func (h *Handler) archive(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, ok := actor(w, r)
		if !ok {
			return
		}
		id, _, ok := params(w, r, false)
		if !ok {
			return
		}
		s, err := h.svc.SetArchived(r.Context(), a, id, archived)
		if err != nil {
			writeErr(w, err)
			return
		}
		response.JSON(w, http.StatusOK, s, nil)
	}
}

// Teach starts drafting a skill from a demonstration: multipart (name or
// skill_id, notes, file) or JSON (name or skill_id, notes).
func (h *Handler) Teach(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	// A recording can take longer to upload than the server's default read
	// timeout; extend it for this request only.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(10 * time.Minute))
	var in TeachInput
	var skillID string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		r.Body = http.MaxBytesReader(w, r.Body, MaxTeachBytes+(1<<20))
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_FORM", "expected a multipart upload of at most 200 MiB", nil)
			return
		}
		defer r.MultipartForm.RemoveAll()
		in.Name, in.Notes, skillID = r.FormValue("name"), r.FormValue("notes"), r.FormValue("skill_id")
		if file, header, err := r.FormFile("file"); err == nil {
			defer file.Close()
			tmp, err := os.CreateTemp("", "teach-upload-*"+filepath.Ext(header.Filename))
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "INTERNAL", "couldn't buffer the recording", nil)
				return
			}
			if _, err := io.Copy(tmp, file); err != nil {
				tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
				os.Remove(tmp.Name()) // #nosec G703,G104 -- path is server-generated by os.CreateTemp
				response.Error(w, http.StatusBadRequest, "INVALID_FORM", "couldn't read the recording", nil)
				return
			}
			tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
			in.FilePath, in.Filename, in.MIME = tmp.Name(), header.Filename, header.Header.Get("Content-Type")
		}
	} else {
		var body struct {
			Name    string `json:"name"`
			SkillID string `json:"skill_id"`
			Notes   string `json:"notes"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&body); err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
			return
		}
		in.Name, in.Notes, skillID = body.Name, body.Notes, body.SkillID
	}
	if skillID != "" {
		id, err := uuid.Parse(skillID)
		if err != nil {
			if in.FilePath != "" {
				os.Remove(in.FilePath) // #nosec G703,G104 -- path is server-generated by os.CreateTemp
			}
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid skill id", nil)
			return
		}
		in.SkillID = &id
	}
	sess, err := h.teacher.Start(r.Context(), a, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusAccepted, sess, nil)
}

func (h *Handler) TeachSession(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "session"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid session id", nil)
		return
	}
	s, err := h.teacher.Session(r.Context(), a.OrgID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, s, nil)
}

// PGAudit writes skill events to audit_logs.
type PGAudit struct{ pool Pool }

func NewPGAudit(pool Pool) *PGAudit { return &PGAudit{pool: pool} }

func (a *PGAudit) Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	body, _ := json.Marshal(details)
	_, err := a.pool.Exec(ctx, `INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1,$2,$3,$4,'skill',$5,'success',$6)`, orgID, userID, userID.String(), act, resourceID, body)
	return err
}
