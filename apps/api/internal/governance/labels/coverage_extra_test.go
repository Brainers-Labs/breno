package labels

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestServiceDeleteAndGet(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws := uuid.New()
	lbl, _ := svc.CreateLabel(context.Background(), ws, "HR", SensitivityInternal, "", nil)
	if _, err := svc.GetLabel(context.Background(), uuid.Nil); err == nil {
		t.Fatal("should err nil id")
	}
	got, err := svc.GetLabel(context.Background(), lbl.ID)
	if err != nil || got.ID != lbl.ID {
		t.Fatal("get failed")
	}
	if err := svc.DeleteLabel(context.Background(), lbl.WorkspaceID, lbl.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteLabel(context.Background(), uuid.New(), uuid.Nil); err == nil {
		t.Fatal("should err nil delete")
	}
	if _, err := svc.ListLabels(context.Background(), uuid.Nil); err == nil {
		t.Fatal("should err nil ws")
	}
}

func TestServiceGrantErrors(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws := uuid.New()
	_, err := svc.GrantToRole(context.Background(), uuid.Nil, uuid.New(), uuid.New(), nil)
	if err == nil {
		t.Fatal("should err nil ws")
	}
	_, err = svc.GrantToUser(context.Background(), ws, uuid.Nil, uuid.New(), nil)
	if err == nil {
		t.Fatal("should err nil label")
	}
	if err := svc.RevokeGrant(context.Background(), uuid.New(), uuid.Nil); err == nil {
		t.Fatal("should err nil grant")
	}
	if _, err := svc.ListGrants(context.Background(), uuid.Nil); err == nil {
		t.Fatal("should err nil ws list grants")
	}
	if _, err := svc.Allowed(context.Background(), uuid.Nil, uuid.New(), nil); err == nil {
		t.Fatal("should err nil ws allowed")
	}
}

func TestGrantToUserSuccess(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws := uuid.New()
	user := uuid.New()
	lbl, _ := svc.CreateLabel(context.Background(), ws, "Conf", SensitivityConfidential, "", nil)
	g, err := svc.GrantToUser(context.Background(), ws, lbl.ID, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g.UserID == nil || *g.UserID != user {
		t.Fatal("user grant mismatch")
	}
}

func TestRepositoryErrorPaths(t *testing.T) {
	poolErr := &fakePool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow{scan: func(...any) error { return pgx.ErrNoRows }}
		},
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return nil, pgx.ErrNoRows
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag(""), pgx.ErrNoRows
		},
	}
	r := NewRepositoryWithPool(poolErr)
	_, err := r.GetLabel(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("should err")
	}
	_, err = r.GetLabelBySensitivity(context.Background(), uuid.New(), SensitivityConfidential)
	if err == nil {
		t.Fatal("should err")
	}
	_, err = r.ListLabels(context.Background(), uuid.New())
	if err == nil {
		t.Fatalf("list should err on query fail")
	}
}

func TestFilterSensitivities(t *testing.T) {
	allowed := map[string]struct{}{SensitivityPublic: {}, SensitivityInternal: {}}
	in := []string{SensitivityPublic, SensitivityConfidential, SensitivityInternal}
	out := FilterSensitivities(allowed, in)
	if len(out) != 2 {
		t.Fatalf("got %d", len(out))
	}
}

func TestNormalize(t *testing.T) {
	if Normalize("") != SensitivityInternal {
		t.Fatal("normalize empty")
	}
	if Normalize(SensitivityConfidential) != SensitivityConfidential {
		t.Fatal("normalize passthrough")
	}
	if rank("unknown") != -1 {
		t.Fatal("rank unknown")
	}
	if !IsValidSensitivity(SensitivityPublic) {
		t.Fatal("public valid")
	}
}

func TestGrantFuncs(t *testing.T) {
	uid := uuid.New()
	g := Grant{RoleID: &uid}
	if !g.IsRoleGrant() || g.IsUserGrant() {
		t.Fatal("role check")
	}
	g2 := Grant{UserID: &uid}
	if !g2.IsUserGrant() || g2.IsRoleGrant() {
		t.Fatal("user check")
	}
}

func TestHandlerInvalidBodies(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	ws := uuid.New()
	user := uuid.New()
	// invalid json create
	req := httptest.NewRequest("POST", "/labels", bytes.NewReader([]byte(`{bad`)))
	req = req.WithContext(ctxWithIdentity(user, ws))
	w := httptest.NewRecorder()
	h.Create(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400 got %d", w.Code)
	}
	// grant without role/user
	body, _ := json.Marshal(map[string]string{"label_id": uuid.New().String()})
	req2 := httptest.NewRequest("POST", "/labels/grants", bytes.NewReader(body))
	req2 = req2.WithContext(ctxWithIdentity(user, ws))
	w2 := httptest.NewRecorder()
	h.CreateGrant(w2, req2)
	if w2.Code != 400 {
		t.Fatalf("expected 400 got %d", w2.Code)
	}
}
