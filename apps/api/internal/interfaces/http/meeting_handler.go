package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxMeetingAudioMemory = 32 << 20 // 32 MiB in memory before spilling to disk

type MeetingHandler struct {
	svc *meetings.Service
}

func NewMeetingHandler(svc *meetings.Service) *MeetingHandler {
	return &MeetingHandler{svc: svc}
}

type createMeetingRequest struct {
	Title      string `json:"title"`
	Transcript string `json:"transcript"`
}

// CreateMeeting accepts EITHER a JSON body {title, transcript} or a multipart
// upload with an audio "file" (transcribed first). Both produce minutes.
func (h *MeetingHandler) CreateMeeting(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.createFromAudio(w, r, id.OrganizationID, id.UserID)
		return
	}

	var req createMeetingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid meeting payload", nil)
		return
	}
	m, err := h.svc.CreateFromTranscript(r.Context(), id.OrganizationID, id.UserID, req.Title, req.Transcript)
	if err != nil {
		h.writeCreateError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, m, nil)
}

func (h *MeetingHandler) createFromAudio(w http.ResponseWriter, r *http.Request, orgID, userID uuid.UUID) {
	if err := r.ParseMultipartForm(maxMeetingAudioMemory); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "invalid multipart form data", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field", nil)
		return
	}
	defer file.Close()

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = header.Filename
	}

	// The transcriber reads from a path, so spill the upload to a temp file.
	tmp, err := os.CreateTemp("", "meeting-*"+filepathExt(header.Filename))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not buffer audio", nil)
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, file); err != nil {
		tmp.Close()
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not read audio", nil)
		return
	}
	tmp.Close()

	m, err := h.svc.CreateFromAudio(r.Context(), orgID, userID, title, tmp.Name())
	if err != nil {
		h.writeCreateError(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, m, nil)
}

func (h *MeetingHandler) writeCreateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, meetings.ErrEmptyTranscript):
		response.Error(w, http.StatusBadRequest, "EMPTY_TRANSCRIPT", err.Error(), nil)
	case errors.Is(err, meetings.ErrTranscriptionUnavailable):
		response.Error(w, http.StatusServiceUnavailable, "TRANSCRIPTION_UNAVAILABLE", err.Error(), nil)
	default:
		response.Error(w, http.StatusInternalServerError, "MEETING_FAILED", "could not create meeting", nil)
	}
}

// ListMeetings returns the org's meetings (summaries).
func (h *MeetingHandler) ListMeetings(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	list, err := h.svc.ListMeetings(r.Context(), id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not list meetings", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"meetings": list}, nil)
}

// GetMeeting returns one meeting with action items and transcript.
func (h *MeetingHandler) GetMeeting(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	mid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid meeting id", nil)
		return
	}
	m, err := h.svc.GetMeeting(r.Context(), id.OrganizationID, mid)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "meeting not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, m, nil)
}

type updateActionItemRequest struct {
	Status string `json:"status"`
}

// UpdateActionItem toggles an action item open/done.
func (h *MeetingHandler) UpdateActionItem(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	itemID, err := uuid.Parse(chi.URLParam(r, "itemID"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid action item id", nil)
		return
	}
	var req updateActionItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid payload", nil)
		return
	}
	if err := h.svc.SetActionItemStatus(r.Context(), id.OrganizationID, itemID, req.Status); err != nil {
		response.Error(w, http.StatusBadRequest, "UPDATE_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"updated": true}, nil)
}

// GetMeetingPrep prepares a pre-meeting context dossier for an upcoming meeting.
func (h *MeetingHandler) GetMeetingPrep(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}

	title := r.URL.Query().Get("title")
	if title == "" {
		title = "Upcoming Meeting"
	}
	attendeesParam := r.URL.Query().Get("attendees")
	var attendees []string
	if attendeesParam != "" {
		attendees = strings.Split(attendeesParam, ",")
	}

	dossier, err := h.svc.GeneratePreMeetingDossier(r.Context(), id.OrganizationID, title, attendees, nil)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, dossier, nil)
}

// filepathExt returns the lowercased extension (with dot) or ".audio".
func filepathExt(name string) string {
	i := strings.LastIndex(name, ".")
	if i < 0 || i == len(name)-1 {
		return ".audio"
	}
	return strings.ToLower(name[i:])
}
