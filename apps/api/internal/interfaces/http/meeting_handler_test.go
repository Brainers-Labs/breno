package http

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/meetings"
	"github.com/google/uuid"
)

func newTestMeetingHandler() *MeetingHandler {
	return NewMeetingHandler(meetings.NewService(nil, nil, nil))
}

func TestMeetingHandler_CreateMeeting_RequiresIdentity(t *testing.T) {
	h := newTestMeetingHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/meetings", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.CreateMeeting(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestMeetingHandler_CreateMeeting_InvalidJSONBody(t *testing.T) {
	h := newTestMeetingHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/meetings", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.CreateMeeting(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestMeetingHandler_CreateMeeting_MultipartMissingFile(t *testing.T) {
	h := newTestMeetingHandler()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("title", "standup")
	mw.Close()

	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/meetings", &buf), uuid.New())
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	h.CreateMeeting(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a multipart request missing the 'file' field, got %d", rec.Code)
	}
}

func TestMeetingHandler_ListMeetings_RequiresIdentity(t *testing.T) {
	h := newTestMeetingHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/meetings", nil)
	rec := httptest.NewRecorder()

	h.ListMeetings(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestMeetingHandler_GetMeeting_InvalidID(t *testing.T) {
	h := newTestMeetingHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/meetings/x", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.GetMeeting(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed meeting id, got %d", rec.Code)
	}
}

func TestMeetingHandler_UpdateActionItem_InvalidItemID(t *testing.T) {
	h := newTestMeetingHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/meetings/x/items/y", bytes.NewBufferString(`{"status":"done"}`)), "itemID", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateActionItem(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed action item id, got %d", rec.Code)
	}
}

func TestFilepathExt(t *testing.T) {
	cases := map[string]string{
		"recording.mp3": ".mp3",
		"CALL.WAV":      ".wav",
		"noext":         ".audio",
		"trailing.":     ".audio",
		"a.b.c.flac":    ".flac",
		"":              ".audio",
	}
	for name, want := range cases {
		if got := filepathExt(name); got != want {
			t.Errorf("filepathExt(%q) = %q, want %q", name, got, want)
		}
	}
}
