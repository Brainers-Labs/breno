package platform

import (
	"testing"

	"github.com/google/uuid"
)

func TestSCIMEmailForCreate_PrefersPrimaryEmail(t *testing.T) {
	in := &SCIMUser{
		UserName: "fallback@example.com",
		Emails: []SCIMEmail{
			{Value: "secondary@example.com"},
			{Value: "PRIMARY@Example.com", Primary: true},
		},
	}
	if got := SCIMEmailForCreate(in); got != "primary@example.com" {
		t.Errorf("expected normalized primary email, got %q", got)
	}
}

func TestSCIMEmailForCreate_FallsBackToUserName(t *testing.T) {
	in := &SCIMUser{UserName: "  User@Example.com "}
	if got := SCIMEmailForCreate(in); got != "user@example.com" {
		t.Errorf("expected normalized userName, got %q", got)
	}
}

func TestToSCIMUser_MapsActiveFromStatus(t *testing.T) {
	active := ToSCIMUser(&UserDTO{ID: uuid.New(), Email: "a@b.com", Name: "A", Status: "active"})
	if !active.Active {
		t.Error("active user should map to SCIM active=true")
	}
	disabled := ToSCIMUser(&UserDTO{ID: uuid.New(), Email: "a@b.com", Name: "A", Status: "disabled"})
	if disabled.Active {
		t.Error("disabled user should map to SCIM active=false")
	}
	if active.Schemas[0] != scimUserSchema {
		t.Errorf("wrong schema: %v", active.Schemas)
	}
}

func TestPatchSetsActive_DeactivationForms(t *testing.T) {
	// Okta form: replace with a value object.
	oktaStyle := &SCIMPatchOp{Operations: []SCIMPatchOpEntry{
		{Op: "replace", Value: map[string]interface{}{"active": false}},
	}}
	active, addressed := PatchSetsActive(oktaStyle)
	if !addressed || active {
		t.Errorf("okta-style deactivation not detected: addressed=%v active=%v", addressed, active)
	}

	// Path form: replace active directly.
	pathStyle := &SCIMPatchOp{Operations: []SCIMPatchOpEntry{
		{Op: "replace", Path: "active", Value: true},
	}}
	active, addressed = PatchSetsActive(pathStyle)
	if !addressed || !active {
		t.Errorf("path-style reactivation not detected: addressed=%v active=%v", addressed, active)
	}

	// Unrelated patch: not addressed.
	other := &SCIMPatchOp{Operations: []SCIMPatchOpEntry{
		{Op: "replace", Path: "displayName", Value: "New Name"},
	}}
	if _, addressed := PatchSetsActive(other); addressed {
		t.Error("unrelated patch should not be treated as an active change")
	}
}

func TestToSCIMList_WrapsResources(t *testing.T) {
	list := ToSCIMList([]*UserDTO{
		{ID: uuid.New(), Email: "a@b.com", Status: "active"},
		{ID: uuid.New(), Email: "c@d.com", Status: "disabled"},
	})
	if list.TotalResults != 2 || len(list.Resources) != 2 {
		t.Errorf("expected 2 resources, got total=%d len=%d", list.TotalResults, len(list.Resources))
	}
	if list.Schemas[0] != scimListSchema {
		t.Errorf("wrong list schema: %v", list.Schemas)
	}
}
