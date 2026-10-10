package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/search"
	domain "company-brain/api/internal/domain/search"
	"company-brain/api/internal/metering"
	"github.com/google/uuid"
)

func newTestSearchHandler() *SearchHandler {
	return NewSearchHandler(nil, nil, search.NewQueryAnalyzer(), nil, metering.NewService(nil))
}

type fakeFlagsAlwaysOn struct{}

func (fakeFlagsAlwaysOn) IsEnabled(ctx context.Context, orgID, flagKey string) bool { return true }

type fakeAskBilling struct{ balance int64 }

func (f fakeAskBilling) Balance(ctx context.Context, orgID uuid.UUID) (int64, error) {
	return f.balance, nil
}

func TestSearchHandler_Ask_RefusesWhenOutOfCoins(t *testing.T) {
	h := newTestSearchHandler()
	h.SetBilling(fakeAskBilling{balance: 0})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/search/ask", bytes.NewBufferString(`{"question":"hi"}`)), uuid.New())
	rec := httptest.NewRecorder()

	h.Ask(rec, req)

	if rec.Code != http.StatusPaymentRequired {
		t.Errorf("expected 402 for an empty wallet, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSearchHandler_Ask_ProceedsWithCoinsAvailable(t *testing.T) {
	// answerService is nil in this test handler, so reaching it panics — a
	// panic here (rather than the 402 this test guards against) is itself
	// proof the balance check let the request through, which recover()
	// turns into a passing assertion instead of a failed test run.
	h := newTestSearchHandler()
	h.SetBilling(fakeAskBilling{balance: 500})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/search/ask", bytes.NewBufferString(`{"question":"hi"}`)), uuid.New())
	rec := httptest.NewRecorder()

	defer func() {
		if recover() == nil {
			t.Error("expected the request to reach the (nil) answer service rather than being refused")
		}
	}()
	h.Ask(rec, req)
	t.Error("expected a panic reaching the nil answerService, got none — the balance check may not be running at all")
}

func TestSearchHandler_AskStream_RefusesWhenOutOfCoins(t *testing.T) {
	h := newTestSearchHandler()
	h.SetFlags(fakeFlagsAlwaysOn{})
	h.SetBilling(fakeAskBilling{balance: 0})
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/search/ask/stream?question=hi", nil), uuid.New())
	rec := httptest.NewRecorder()

	h.AskStream(rec, req)

	if rec.Code != http.StatusPaymentRequired {
		t.Errorf("expected 402 for an empty wallet, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSearchHandler_Ask_NoBillingConfiguredNeverRefuses(t *testing.T) {
	// Billing unset entirely (nil) must behave exactly like today: never
	// refuse on balance grounds. Same panic-as-proof pattern as above.
	h := newTestSearchHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/search/ask", bytes.NewBufferString(`{"question":"hi"}`)), uuid.New())
	rec := httptest.NewRecorder()

	defer func() {
		if recover() == nil {
			t.Error("expected the request to reach the (nil) answer service rather than being refused")
		}
	}()
	h.Ask(rec, req)
	t.Error("expected a panic reaching the nil answerService, got none")
}

func TestSearchHandler_Ask_InvalidJSONBody(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/ask", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Ask(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSearchHandler_Ask_RequiresIdentity(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/ask", bytes.NewBufferString(`{"question":"hi"}`))
	rec := httptest.NewRecorder()

	h.Ask(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSearchHandler_AskStream_RequiresIdentity(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/search/ask/stream?question=hi", nil)
	rec := httptest.NewRecorder()

	h.AskStream(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSearchHandler_AskStream_FeatureDisabledWithoutFlags(t *testing.T) {
	h := newTestSearchHandler() // flags unset -> IsEnabled treated as false
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/search/ask/stream?question=hi", nil), uuid.New())
	rec := httptest.NewRecorder()

	h.AskStream(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 when the streaming_answers flag isn't wired/enabled, got %d", rec.Code)
	}
}

func TestSearchHandler_AskStream_MissingQuestion(t *testing.T) {
	h := newTestSearchHandler()
	h.SetFlags(fakeFlagsAlwaysOn{})
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/search/ask/stream", nil), uuid.New())
	rec := httptest.NewRecorder()

	h.AskStream(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing question, got %d", rec.Code)
	}
}

func TestSearchHandler_Query_InvalidJSONBody(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/query", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Query(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSearchHandler_Query_RequiresIdentity(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/query", bytes.NewBufferString(`{"query":"hi"}`))
	rec := httptest.NewRecorder()

	h.Query(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSearchHandler_Feedback_InvalidJSONBody(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/feedback", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Feedback(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestSearchHandler_Feedback_RequiresIdentity(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/feedback", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()

	h.Feedback(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestSearchHandler_History_RequiresIdentity(t *testing.T) {
	h := newTestSearchHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/search/history", nil)
	rec := httptest.NewRecorder()

	h.History(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestBuildAnswerData_SuggestionsUseTopRetrievedEntityWhenPresent(t *testing.T) {
	entry := &domain.SearchHistoryEntry{Answer: "x", RetrievedEntities: []string{"Acme Corp"}}
	data := newTestSearchHandler().buildAnswerData(context.Background(), entry, nil, nil)
	if len(data.Suggestions) == 0 || data.Suggestions[0] != "Who owns Acme Corp?" {
		t.Errorf("expected entity-aware suggestions, got %v", data.Suggestions)
	}
}

func TestBuildAnswerData_SuggestionsFallBackWithoutEntities(t *testing.T) {
	entry := &domain.SearchHistoryEntry{Answer: "x"}
	data := newTestSearchHandler().buildAnswerData(context.Background(), entry, nil, nil)
	if len(data.Suggestions) == 0 || data.Suggestions[0] == "" {
		t.Error("expected non-empty fallback suggestions")
	}
}

// Every citation carries its item's source when the item was synced.
func TestBuildAnswerData_CitationsCarryProvenance(t *testing.T) {
	when := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	chunks := []*domain.RetrievalCandidate{{ChunkID: "c1", DocumentID: "d1"}, {ChunkID: "c2", DocumentID: "d2"}}
	src := &dto.SourceRef{Provider: "google_drive", ConnectionName: "Drive", URL: "https://docs.google.com/d/1", Author: "Maya", UpdatedAt: &when, Syncing: true}
	data := newTestSearchHandler().buildAnswerData(context.Background(), &domain.SearchHistoryEntry{}, chunks, map[string]*dto.SourceRef{"d1": src})
	if data.Evidence[0].Source != src || data.Evidence[1].Source != nil {
		t.Fatalf("citations %+v %+v", data.Evidence[0].Source, data.Evidence[1].Source)
	}
}
