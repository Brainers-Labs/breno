package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"company-brain/api/internal/application/notifications"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestNotificationHandler_Inbox(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx := context.Background()
	client, err := postgres.NewClientWithDSN(ctx, dsn, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	orgID, userID := uuid.New(), uuid.New()
	if _, err := client.Pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'Notify test')`, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Pool.Exec(ctx, `
		INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'U', 'x', 'active')`,
		userID, userID.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	var notificationID uuid.UUID
	if err := client.Pool.QueryRow(ctx, `
		INSERT INTO notifications (user_id, title, message) VALUES ($1, 'Hello', 'body') RETURNING id`,
		userID).Scan(&notificationID); err != nil {
		t.Fatal(err)
	}

	h := NewNotificationHandler(notifications.NewService(client))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rc := &types.RequestContext{Identity: &types.Identity{
				UserID: userID, OrganizationID: orgID, Roles: []types.Role{{Name: "member"}},
			}}
			next.ServeHTTP(w, r.WithContext(types.ToContext(r.Context(), rc)))
		})
	})
	r.Route("/notifications", func(r chi.Router) {
		r.Get("/", h.List)
		r.Post("/{id}/read", h.MarkRead)
		r.Post("/read-all", h.MarkAllRead)
	})

	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	rec := do(http.MethodGet, "/notifications?limit=10")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Data struct {
			Notifications []notifications.Notification `json:"notifications"`
			UnreadCount   int                          `json:"unread_count"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data.Notifications) != 1 || body.Data.UnreadCount != 1 {
		t.Fatalf("inbox = %+v", body.Data)
	}

	if rec := do(http.MethodPost, "/notifications/"+notificationID.String()+"/read"); rec.Code != http.StatusOK {
		t.Fatalf("mark read status = %d: %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/notifications/not-a-uuid/read"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", rec.Code)
	}
	if rec := do(http.MethodPost, "/notifications/read-all"); rec.Code != http.StatusOK {
		t.Fatalf("mark all status = %d: %s", rec.Code, rec.Body)
	}

	plain := chi.NewRouter()
	plain.Route("/notifications", func(r chi.Router) {
		r.Get("/", h.List)
		r.Post("/{id}/read", h.MarkRead)
		r.Post("/read-all", h.MarkAllRead)
	})
	rec = httptest.NewRecorder()
	plain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/notifications", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", rec.Code)
	}
}
