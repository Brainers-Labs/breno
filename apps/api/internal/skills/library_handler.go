package skills

import (
	"net/http"

	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
)

// Library lists library skills and toolkits with this workspace's state.
func (h *Handler) Library(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	skills, kits, err := h.svc.Library(r.Context(), a.OrgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"skills": skills, "toolkits": kits, "can_review": a.canReview()}, nil)
}

// LibraryEntry returns one library skill with its SKILL.md body.
func (h *Handler) LibraryEntry(w http.ResponseWriter, r *http.Request) {
	if _, ok := actor(w, r); !ok {
		return
	}
	ls, err := h.svc.LibraryEntry(chi.URLParam(r, "key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, ls, nil)
}

// InstallLibrary adds one library skill to the workspace.
func (h *Handler) InstallLibrary(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	sk, err := h.svc.Install(r.Context(), a, chi.URLParam(r, "key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, sk, nil)
}

// InstallToolkit adds every skill in a toolkit.
func (h *Handler) InstallToolkit(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	out, err := h.svc.InstallToolkit(r.Context(), a, chi.URLParam(r, "key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, out, nil)
}
