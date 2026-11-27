package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxMeetingAudioMemory = 32 << 20 // 32 MiB in memory before spilling to disk

// meetingService is the slice of meetings.Service the HTTP layer needs.
type meetingService interface {
	StartFromTranscript(ctx context.Context, orgID, userID uuid.UUID, title, transcript string) (*meetings.Meeting, error)
	StartFromAudio(ctx context.Context, orgID, userID uuid.UUID, title, filePath string, done func()) (*meetings.Meeting, error)
	SetHeldOn(ctx context.Context, orgID, meetingID uuid.UUID, day time.Time) error
	ListMeetings(ctx context.Context, orgID uuid.UUID) ([]meetings.Meeting, error)
	GetMeeting(ctx context.Context, orgID, id uuid.UUID) (*meetings.Meeting, error)
	StartAnalysis(ctx context.Context, orgID, meetingID uuid.UUID) (*meetings.Analysis, error)
	GetAnalysis(ctx context.Context, orgID, meetingID uuid.UUID) (*meetings.Analysis, error)
	SetActionItemStatus(ctx context.Context, orgID, itemID uuid.UUID, status string) error
	GeneratePreMeetingDossier(ctx context.Context, orgID uuid.UUID, title string, attendees []string, startTime *time.Time) (*meetings.PreMeetingDossier, error)
}

type MeetingHandler struct {
	svc meetingService
}

func NewMeetingHandler(svc meetingService) *MeetingHandler {
	return &MeetingHandler{svc: svc}
}

type createMeetingRequest struct {
	Title      string `json:"title"`
	Transcript string `json:"transcript"`
	// HeldOn is the day the meeting took place (YYYY-MM-DD); optional.
	HeldOn string `json:"held_on"`
}

// parseHeldOn reads the optional meeting date. An empty value means "the day it
// was added"; a bad one is refused so a typo never silently changes the date
// citations carry.
func parseHeldOn(v string) (time.Time, bool, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false, nil
	}
	d, err := time.Parse("2006-01-02", v)
	if err != nil || d.After(time.Now().AddDate(0, 0, 1)) {
		return time.Time{}, false, errors.New("held_on must be a date like 2026-10-14, not in the future")
	}
	return d, true, nil
}

// CreateMeeting accepts EITHER a JSON body {title, transcript} or a multipart
// upload with an audio "file" (transcribed first). Both produce minutes.
func (h *MeetingHandler) CreateMeeting(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30) // hard cap: 1 GiB per meeting upload

	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.createFromAudio(w, r, id.OrganizationID, id.UserID)
		return
	}

	var req createMeetingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid meeting payload", nil)
		return
	}
	day, hasDay, err := parseHeldOn(req.HeldOn)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}
	// Saved at once and finished in the background: the minutes of a long
	// transcript take longer than a web request may.
	m, err := h.svc.StartFromTranscript(r.Context(), id.OrganizationID, id.UserID, req.Title, req.Transcript)
	if err != nil {
		h.writeCreateError(w, err)
		return
	}
	if hasDay {
		if err := h.svc.SetHeldOn(r.Context(), id.OrganizationID, uuid.MustParse(m.ID), day); err == nil {
			m.HeldOn = day.Format("2006-01-02")
		}
	}
	response.JSON(w, http.StatusAccepted, m, nil)
}

func (h *MeetingHandler) createFromAudio(w http.ResponseWriter, r *http.Request, orgID, userID uuid.UUID) {
	if err := r.ParseMultipartForm(maxMeetingAudioMemory); err != nil { // #nosec G120 -- MaxBytesReader caps the multipart body
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "invalid multipart form data", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field", nil)
		return
	}
	defer file.Close()

	title := strings.TrimSpace(r.FormValue("title")) // #nosec G120 -- MaxBytesReader caps the multipart body
	if title == "" {
		title = header.Filename
	}

	day, hasDay, err := parseHeldOn(r.FormValue("held_on")) // #nosec G120 -- MaxBytesReader caps the multipart body
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	// The transcriber reads from a path, so spill the upload to a temp file.
	// The file outlives this request: the recording is transcribed in the
	// background, which removes it when it is done.
	tmp, err := os.CreateTemp("", "meeting-*"+filepathExt(header.Filename))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not buffer audio", nil)
		return
	}
	if _, err := io.Copy(tmp, file); err != nil {
		tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		os.Remove(tmp.Name()) // #nosec G703,G104 -- path is server-generated by os.CreateTemp
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not read audio", nil)
		return
	}
	tmp.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned

	path := tmp.Name()
	m, err := h.svc.StartFromAudio(r.Context(), orgID, userID, title, path, func() { os.Remove(path) }) // #nosec G703,G104 -- path is server-generated by os.CreateTemp
	if err != nil {
		os.Remove(path) // #nosec G703,G104 -- path is server-generated by os.CreateTemp
		h.writeCreateError(w, err)
		return
	}
	if hasDay {
		if err := h.svc.SetHeldOn(r.Context(), orgID, uuid.MustParse(m.ID), day); err == nil {
			m.HeldOn = day.Format("2006-01-02")
		}
	}
	response.JSON(w, http.StatusAccepted, m, nil)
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

// StartAnalysis begins (or re-runs) the meeting's analysis in the background.
func (h *MeetingHandler) StartAnalysis(w http.ResponseWriter, r *http.Request) {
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
	a, err := h.svc.StartAnalysis(r.Context(), id.OrganizationID, mid)
	switch {
	case errors.Is(err, meetings.ErrMeetingNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "meeting not found", nil)
	case errors.Is(err, meetings.ErrMeetingNotReady):
		response.Error(w, http.StatusConflict, "MEETING_NOT_READY", err.Error(), nil)
	case err != nil:
		response.Error(w, http.StatusServiceUnavailable, "ANALYSIS_UNAVAILABLE", err.Error(), nil)
	default:
		response.JSON(w, http.StatusAccepted, a, nil)
	}
}

// GetAnalysis returns the meeting's analysis: its status and findings.
func (h *MeetingHandler) GetAnalysis(w http.ResponseWriter, r *http.Request) {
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
	a, err := h.svc.GetAnalysis(r.Context(), id.OrganizationID, mid)
	switch {
	case errors.Is(err, meetings.ErrMeetingNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "meeting not found", nil)
	case errors.Is(err, meetings.ErrNoAnalysis):
		response.Error(w, http.StatusNotFound, "NO_ANALYSIS", "this meeting has not been analysed yet", nil)
	case err != nil:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not read the analysis", nil)
	default:
		response.JSON(w, http.StatusOK, a, nil)
	}
}

// ExportAnalysisCSV downloads the findings as a spreadsheet.
func (h *MeetingHandler) ExportAnalysisCSV(w http.ResponseWriter, r *http.Request) {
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
	a, err := h.svc.GetAnalysis(r.Context(), id.OrganizationID, mid)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NO_ANALYSIS", "this meeting has not been analysed yet", nil)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="meeting-analysis-`+a.MeetingDate+`.csv"`)
	_, _ = w.Write([]byte("ï»¿")) // a byte-order mark so Excel reads UTF-8
	_ = meetings.WriteAnalysisCSV(w, a)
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
