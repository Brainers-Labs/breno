package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/meetings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type fakeMeetings struct {
	startErr, listErr, getErr, analysisErr, actionErr, prepErr error
}

func (f *fakeMeetings) StartFromTranscript(context.Context, uuid.UUID, uuid.UUID, string, string) (*meetings.Meeting, error) {
	return &meetings.Meeting{ID: uuid.NewString()}, f.startErr
}
func (f *fakeMeetings) StartFromAudio(context.Context, uuid.UUID, uuid.UUID, string, string, func()) (*meetings.Meeting, error) {
	return &meetings.Meeting{ID: uuid.NewString()}, f.startErr
}
func (f *fakeMeetings) SetHeldOn(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	return nil
}
func (f *fakeMeetings) ListMeetings(context.Context, uuid.UUID) ([]meetings.Meeting, error) {
	return []meetings.Meeting{{}}, f.listErr
}
func (f *fakeMeetings) GetMeeting(context.Context, uuid.UUID, uuid.UUID) (*meetings.Meeting, error) {
	return &meetings.Meeting{ID: uuid.NewString()}, f.getErr
}
func (f *fakeMeetings) StartAnalysis(context.Context, uuid.UUID, uuid.UUID) (*meetings.Analysis, error) {
	return &meetings.Analysis{}, f.analysisErr
}
func (f *fakeMeetings) GetAnalysis(context.Context, uuid.UUID, uuid.UUID) (*meetings.Analysis, error) {
	return &meetings.Analysis{MeetingDate: "2026-11-27"}, f.analysisErr
}
func (f *fakeMeetings) SetActionItemStatus(context.Context, uuid.UUID, uuid.UUID, string) error {
	return f.actionErr
}
func (f *fakeMeetings) GeneratePreMeetingDossier(context.Context, uuid.UUID, string, []string, *time.Time) (*meetings.PreMeetingDossier, error) {
	return &meetings.PreMeetingDossier{}, f.prepErr
}

func meetingRouter(h *MeetingHandler) http.Handler {
	r := chi.NewRouter()
	r.Post("/meetings", h.CreateMeeting)
	r.Get("/meetings", h.ListMeetings)
	r.Get("/meetings/{id}", h.GetMeeting)
	r.Post("/meetings/{id}/analysis", h.StartAnalysis)
	r.Get("/meetings/{id}/analysis", h.GetAnalysis)
	r.Get("/meetings/{id}/analysis.csv", h.ExportAnalysisCSV)
	r.Patch("/action-items/{itemID}", h.UpdateActionItem)
	r.Get("/meetings/prep", h.GetMeetingPrep)
	return r
}

func meetingRequest(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := withIdentity(httptest.NewRequest(method, path, strings.NewReader(body)), uuid.New())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestMeetingHandler_SuccessPaths(t *testing.T) {
	r := meetingRouter(NewMeetingHandler(&fakeMeetings{}))
	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/meetings", `{"title":"Standup","transcript":"hello"}`, http.StatusAccepted},
		{http.MethodGet, "/meetings", "", http.StatusOK},
		{http.MethodGet, "/meetings/" + uuid.NewString(), "", http.StatusOK},
		{http.MethodPost, "/meetings/" + uuid.NewString() + "/analysis", "", http.StatusAccepted},
		{http.MethodGet, "/meetings/" + uuid.NewString() + "/analysis", "", http.StatusOK},
		{http.MethodGet, "/meetings/" + uuid.NewString() + "/analysis.csv", "", http.StatusOK},
		{http.MethodPatch, "/action-items/" + uuid.NewString(), `{"status":"done"}`, http.StatusOK},
		{http.MethodGet, "/meetings/prep?title=Roadmap&attendees=Ada", "", http.StatusOK},
	}
	for _, tc := range cases {
		if rec := meetingRequest(t, r, tc.method, tc.path, tc.body); rec.Code != tc.want {
			t.Fatalf("%s %s = %d: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestMeetingHandler_ErrorPaths(t *testing.T) {
	r := meetingRouter(NewMeetingHandler(&fakeMeetings{}))
	if rec := meetingRequest(t, r, http.MethodPost, "/meetings", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", rec.Code)
	}
	if rec := meetingRequest(t, r, http.MethodPost, "/meetings", `{"title":"x","held_on":"2999-01-01"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("future held_on = %d", rec.Code)
	}
	if rec := meetingRequest(t, r, http.MethodGet, "/meetings/not-a-uuid", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id = %d", rec.Code)
	}
	if rec := meetingRequest(t, r, http.MethodPatch, "/action-items/not-a-uuid", `{"status":"done"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid item id = %d", rec.Code)
	}

	for _, tc := range []struct {
		err  error
		want int
	}{
		{meetings.ErrEmptyTranscript, http.StatusBadRequest},
		{meetings.ErrTranscriptionUnavailable, http.StatusServiceUnavailable},
		{errors.New("boom"), http.StatusInternalServerError},
	} {
		h := meetingRouter(NewMeetingHandler(&fakeMeetings{startErr: tc.err}))
		if rec := meetingRequest(t, h, http.MethodPost, "/meetings", `{"transcript":"x"}`); rec.Code != tc.want {
			t.Fatalf("start %v = %d, want %d", tc.err, rec.Code, tc.want)
		}
	}

	h := meetingRouter(NewMeetingHandler(&fakeMeetings{
		listErr: errors.New("db"), getErr: errors.New("db"),
		analysisErr: meetings.ErrMeetingNotFound, actionErr: errors.New("bad"),
		prepErr: errors.New("db"),
	}))
	if rec := meetingRequest(t, h, http.MethodGet, "/meetings", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("list error = %d", rec.Code)
	}
	if rec := meetingRequest(t, h, http.MethodGet, "/meetings/"+uuid.NewString(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get error = %d", rec.Code)
	}
	if rec := meetingRequest(t, h, http.MethodPost, "/meetings/"+uuid.NewString()+"/analysis", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("analysis not found = %d", rec.Code)
	}
	if rec := meetingRequest(t, h, http.MethodPatch, "/action-items/"+uuid.NewString(), `{"status":"done"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("action error = %d", rec.Code)
	}
}
