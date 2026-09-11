package labels

import (
	"context"
	"testing"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

func TestEnforcerHRvsStaff(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	enf := NewEnforcer(svc, nil)

	ws := uuid.New()
	hrRole := uuid.New()
	staffRole := uuid.New()
	hrUser := uuid.New()
	staffUser := uuid.New()

	lbl, _ := svc.CreateLabel(context.Background(), ws, "Confidential", SensitivityConfidential, "", nil)
	_, _ = svc.GrantToRole(context.Background(), ws, lbl.ID, hrRole, nil)

	cases := []struct {
		name   string
		user   uuid.UUID
		roles  []uuid.UUID
		sens   string
		wantOK bool
	}{
		{"hr can read confidential", hrUser, []uuid.UUID{hrRole}, SensitivityConfidential, true},
		{"staff cannot read confidential", staffUser, []uuid.UUID{staffRole}, SensitivityConfidential, false},
		{"staff can read internal", staffUser, []uuid.UUID{staffRole}, SensitivityInternal, true},
		{"hr can read internal without grant", hrUser, []uuid.UUID{hrRole}, SensitivityInternal, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := enf.EnforceRead(context.Background(), ws, tc.user, tc.roles, tc.sens)
			if (err == nil) != tc.wantOK {
				t.Fatalf("EnforceRead %s: err %v wantOK %v", tc.name, err, tc.wantOK)
			}
		})
	}
}

func TestEnforcerFilterMemoryRecords(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	enf := NewEnforcer(svc, nil)
	ws := uuid.New()
	hrRole := uuid.New()
	hrUser := uuid.New()
	staffUser := uuid.New()

	lbl, _ := svc.CreateLabel(context.Background(), ws, "Confidential", SensitivityConfidential, "", nil)
	_, _ = svc.GrantToRole(context.Background(), ws, lbl.ID, hrRole, nil)

	records := []*domain.MemoryRecord{
		{ID: uuid.New(), WorkspaceID: ws, Sensitivity: SensitivityInternal, Key: "k1"},
		{ID: uuid.New(), WorkspaceID: ws, Sensitivity: SensitivityConfidential, Key: "salary"},
		{ID: uuid.New(), WorkspaceID: ws, Sensitivity: SensitivityPublic, Key: "k2"},
	}

	hrFiltered, err := enf.FilterMemoryRecords(context.Background(), ws, hrUser, []uuid.UUID{hrRole}, records)
	if err != nil {
		t.Fatal(err)
	}
	if len(hrFiltered) != 3 {
		t.Fatalf("hr should see 3, got %d", len(hrFiltered))
	}

	staffFiltered, err := enf.FilterMemoryRecords(context.Background(), ws, staffUser, nil, records)
	if err != nil {
		t.Fatal(err)
	}
	if len(staffFiltered) != 2 {
		t.Fatalf("staff should see 2 (public+internal), got %d", len(staffFiltered))
	}
	for _, r := range staffFiltered {
		if r.Sensitivity == SensitivityConfidential {
			t.Fatal("staff leaked confidential")
		}
	}
}

func TestEnforcerRequiresWorkspaceAndActor(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	enf := NewEnforcer(svc, nil)
	err := enf.EnforceRead(context.Background(), uuid.Nil, uuid.New(), nil, SensitivityConfidential)
	if err == nil {
		t.Fatal("expected error for nil workspace")
	}
	err = enf.EnforceRead(context.Background(), uuid.New(), uuid.Nil, nil, SensitivityConfidential)
	if err == nil {
		t.Fatal("expected error for nil actor")
	}
}

func TestIsValidSensitivity(t *testing.T) {
	if !IsValidSensitivity(SensitivityConfidential) {
		t.Fatal("confidential should be valid")
	}
	if IsValidSensitivity("secret") {
		t.Fatal("secret should be invalid")
	}
}
