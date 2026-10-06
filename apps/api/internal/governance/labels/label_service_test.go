package labels

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type fakeRepo struct {
	labels map[uuid.UUID]*Label
	grants map[uuid.UUID]*Grant
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{labels: map[uuid.UUID]*Label{}, grants: map[uuid.UUID]*Grant{}}
}

func (f *fakeRepo) CreateLabel(_ context.Context, l *Label) error {
	f.labels[l.ID] = l
	return nil
}
func (f *fakeRepo) GetLabel(_ context.Context, id uuid.UUID) (*Label, error) {
	if v, ok := f.labels[id]; ok {
		return v, nil
	}
	return nil, errNotFound
}
func (f *fakeRepo) GetLabelBySensitivity(_ context.Context, ws uuid.UUID, s string) (*Label, error) {
	for _, l := range f.labels {
		if l.WorkspaceID == ws && l.Sensitivity == s {
			return l, nil
		}
	}
	return nil, errNotFound
}
func (f *fakeRepo) ListLabels(_ context.Context, ws uuid.UUID) ([]*Label, error) {
	var out []*Label
	for _, l := range f.labels {
		if l.WorkspaceID == ws {
			out = append(out, l)
		}
	}
	return out, nil
}
func (f *fakeRepo) DeleteLabel(_ context.Context, ws, id uuid.UUID) error {
	if l, ok := f.labels[id]; ok && l.WorkspaceID == ws {
		delete(f.labels, id)
	}
	return nil
}
func (f *fakeRepo) GrantLabel(_ context.Context, g *Grant) error {
	f.grants[g.ID] = g
	return nil
}
func (f *fakeRepo) RevokeGrant(_ context.Context, ws, id uuid.UUID) error {
	if g, ok := f.grants[id]; ok && g.WorkspaceID == ws {
		delete(f.grants, id)
	}
	return nil
}
func (f *fakeRepo) ListGrants(_ context.Context, ws uuid.UUID) ([]*Grant, error) {
	var out []*Grant
	for _, g := range f.grants {
		if g.WorkspaceID == ws {
			out = append(out, g)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListGrantsForActor(_ context.Context, ws, userID uuid.UUID, roleIDs []uuid.UUID) ([]*Grant, error) {
	var out []*Grant
	roleSet := map[uuid.UUID]struct{}{}
	for _, r := range roleIDs {
		roleSet[r] = struct{}{}
	}
	for _, g := range f.grants {
		if g.WorkspaceID != ws {
			continue
		}
		if g.UserID != nil && *g.UserID == userID {
			out = append(out, g)
		}
		if g.RoleID != nil {
			if _, ok := roleSet[*g.RoleID]; ok {
				out = append(out, g)
			}
		}
	}
	return out, nil
}
func (f *fakeRepo) AllowedSensitivities(_ context.Context, ws, userID uuid.UUID, roleIDs []uuid.UUID) (map[string]struct{}, error) {
	roleSet := map[uuid.UUID]struct{}{}
	for _, r := range roleIDs {
		roleSet[r] = struct{}{}
	}
	out := map[string]struct{}{SensitivityPublic: {}, SensitivityInternal: {}}
	for _, g := range f.grants {
		if g.WorkspaceID != ws {
			continue
		}
		match := false
		if g.UserID != nil && *g.UserID == userID {
			match = true
		}
		if g.RoleID != nil {
			if _, ok := roleSet[*g.RoleID]; ok {
				match = true
			}
		}
		if !match {
			continue
		}
		if lbl, ok := f.labels[g.LabelID]; ok {
			out[lbl.Sensitivity] = struct{}{}
		}
	}
	return out, nil
}

var errNotFound = fmtError("not found")

type fmtError string

func (e fmtError) Error() string { return string(e) }

func TestCanRead(t *testing.T) {
	allowedHR := map[string]struct{}{SensitivityPublic: {}, SensitivityInternal: {}, SensitivityConfidential: {}}
	allowedStaff := map[string]struct{}{SensitivityPublic: {}, SensitivityInternal: {}}

	cases := []struct {
		name    string
		allowed map[string]struct{}
		sens    string
		want    bool
	}{
		{"hr can read confidential", allowedHR, SensitivityConfidential, true},
		{"staff cannot read confidential", allowedStaff, SensitivityConfidential, false},
		{"staff can read internal", allowedStaff, SensitivityInternal, true},
		{"staff can read public", allowedStaff, SensitivityPublic, true},
		{"empty defaults to internal", allowedStaff, "", true},
		{"unknown label denied", allowedStaff, "unknown", false},
		{"hr can read restricted only if granted", allowedHR, SensitivityRestricted, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanRead(tc.allowed, tc.sens); got != tc.want {
				t.Fatalf("CanRead %q got %v want %v", tc.sens, got, tc.want)
			}
		})
	}
}

func TestCreateLabelValidation(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws := uuid.New()
	_, err := svc.CreateLabel(context.Background(), uuid.Nil, "HR", SensitivityConfidential, "", nil)
	if err == nil {
		t.Fatal("expected error for nil workspace")
	}
	_, err = svc.CreateLabel(context.Background(), ws, "", SensitivityConfidential, "", nil)
	if err == nil {
		t.Fatal("expected error for empty name")
	}
	_, err = svc.CreateLabel(context.Background(), ws, "HR", "secret", "", nil)
	if err == nil {
		t.Fatal("expected error for invalid sensitivity")
	}
	lbl, err := svc.CreateLabel(context.Background(), ws, "HR Salaries", SensitivityConfidential, "salary", nil)
	if err != nil {
		t.Fatalf("create valid: %v", err)
	}
	if lbl.Sensitivity != SensitivityConfidential {
		t.Fatalf("sensitivity mismatch")
	}
}

func TestGrantWorkspaceMismatch(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws1 := uuid.New()
	ws2 := uuid.New()
	role := uuid.New()
	lbl, _ := svc.CreateLabel(context.Background(), ws1, "HR", SensitivityConfidential, "", nil)
	_, err := svc.GrantToRole(context.Background(), ws2, lbl.ID, role, nil)
	if err == nil {
		t.Fatal("expected workspace mismatch error")
	}
	_, err = svc.GrantToRole(context.Background(), ws1, lbl.ID, role, nil)
	if err != nil {
		t.Fatalf("grant should succeed: %v", err)
	}
}

func TestAllowedIsolationHRvsStaff(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws := uuid.New()
	hrRole := uuid.New()
	staffRole := uuid.New()
	hrUser := uuid.New()
	staffUser := uuid.New()

	confLbl, _ := svc.CreateLabel(context.Background(), ws, "Confidential", SensitivityConfidential, "", nil)
	_, _ = svc.GrantToRole(context.Background(), ws, confLbl.ID, hrRole, nil)

	hrAllowed, _ := svc.Allowed(context.Background(), ws, hrUser, []uuid.UUID{hrRole})
	staffAllowed, _ := svc.Allowed(context.Background(), ws, staffUser, []uuid.UUID{staffRole})

	if !CanRead(hrAllowed, SensitivityConfidential) {
		t.Fatal("HR should read confidential")
	}
	if CanRead(staffAllowed, SensitivityConfidential) {
		t.Fatal("staff should NOT read confidential")
	}
	if !CanRead(staffAllowed, SensitivityInternal) {
		t.Fatal("staff should read internal")
	}
}

func TestWorkspaceMismatchLabelNotGranted(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ws1 := uuid.New()
	ws2 := uuid.New()
	role := uuid.New()
	user := uuid.New()
	lbl, _ := svc.CreateLabel(context.Background(), ws1, "Confidential", SensitivityConfidential, "", nil)
	_, _ = svc.GrantToRole(context.Background(), ws1, lbl.ID, role, nil)
	allowed, _ := svc.Allowed(context.Background(), ws2, user, []uuid.UUID{role})
	if CanRead(allowed, SensitivityConfidential) {
		t.Fatal("grant in ws1 should not leak to ws2")
	}
}
