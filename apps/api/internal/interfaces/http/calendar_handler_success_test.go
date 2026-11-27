package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/calendar"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type fakeCalendar struct {
	dayErr, rangeErr, createErr, getErr, deleteErr error
}

func (f *fakeCalendar) ListEventsForDay(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]calendar.CalendarEvent, error) {
	return []calendar.CalendarEvent{{}}, f.dayErr
}
func (f *fakeCalendar) ListEventsRange(context.Context, uuid.UUID, uuid.UUID, time.Time, time.Time) ([]calendar.CalendarEvent, error) {
	return []calendar.CalendarEvent{{}}, f.rangeErr
}
func (f *fakeCalendar) CreateEvent(context.Context, uuid.UUID, uuid.UUID, calendar.CreateEventRequest) (*calendar.CalendarEvent, error) {
	return &calendar.CalendarEvent{}, f.createErr
}
func (f *fakeCalendar) GetEvent(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*calendar.CalendarEvent, error) {
	return &calendar.CalendarEvent{}, f.getErr
}
func (f *fakeCalendar) DeleteEvent(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return f.deleteErr
}

func calendarRouter(h *CalendarHandler) http.Handler {
	r := chi.NewRouter()
	r.Get("/calendar/today", h.ListToday)
	r.Get("/calendar", h.ListRange)
	r.Post("/calendar", h.Create)
	r.Get("/calendar/{id}", h.Get)
	r.Delete("/calendar/{id}", h.Delete)
	return r
}

func calendarRequest(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := withIdentity(httptest.NewRequest(method, path, strings.NewReader(body)), uuid.New())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestCalendarHandler_SuccessPaths(t *testing.T) {
	r := calendarRouter(NewCalendarHandler(&fakeCalendar{}))
	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/calendar/today?date=2026-11-27", "", http.StatusOK},
		{http.MethodGet, "/calendar?from=2026-11-27T00:00:00Z&to=2026-11-28T00:00:00Z", "", http.StatusOK},
		{http.MethodPost, "/calendar", `{"title":"Standup"}`, http.StatusCreated},
		{http.MethodGet, "/calendar/" + uuid.NewString(), "", http.StatusOK},
		{http.MethodDelete, "/calendar/" + uuid.NewString(), "", http.StatusOK},
	}
	for _, tc := range cases {
		if rec := calendarRequest(t, r, tc.method, tc.path, tc.body); rec.Code != tc.want {
			t.Fatalf("%s %s = %d: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestCalendarHandler_ErrorPaths(t *testing.T) {
	r := calendarRouter(NewCalendarHandler(&fakeCalendar{}))
	if rec := calendarRequest(t, r, http.MethodPost, "/calendar", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", rec.Code)
	}
	if rec := calendarRequest(t, r, http.MethodGet, "/calendar/not-a-uuid", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("get invalid id = %d", rec.Code)
	}
	if rec := calendarRequest(t, r, http.MethodDelete, "/calendar/not-a-uuid", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("delete invalid id = %d", rec.Code)
	}

	for _, tc := range []struct {
		err  error
		want int
	}{
		{calendar.ErrMissingTitle, http.StatusBadRequest},
		{calendar.ErrInvalidTimes, http.StatusBadRequest},
		{errors.New("boom"), http.StatusInternalServerError},
	} {
		h := calendarRouter(NewCalendarHandler(&fakeCalendar{createErr: tc.err}))
		if rec := calendarRequest(t, h, http.MethodPost, "/calendar", `{"title":"x"}`); rec.Code != tc.want {
			t.Fatalf("create %v = %d", tc.err, rec.Code)
		}
	}

	h := calendarRouter(NewCalendarHandler(&fakeCalendar{
		dayErr: errors.New("db"), rangeErr: errors.New("db"),
		getErr: calendar.ErrEventNotFound, deleteErr: calendar.ErrEventNotFound,
	}))
	if rec := calendarRequest(t, h, http.MethodGet, "/calendar/today", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("day error = %d", rec.Code)
	}
	if rec := calendarRequest(t, h, http.MethodGet, "/calendar", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("range error = %d", rec.Code)
	}
	if rec := calendarRequest(t, h, http.MethodGet, "/calendar/"+uuid.NewString(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get not found = %d", rec.Code)
	}
	if rec := calendarRequest(t, h, http.MethodDelete, "/calendar/"+uuid.NewString(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("delete not found = %d", rec.Code)
	}
}
