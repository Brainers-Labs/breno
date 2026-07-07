package platform

import (
	"strings"

	"github.com/google/uuid"
)

// SCIM 2.0 (RFC 7643/7644) User resource, minimal profile for enterprise
// provisioning from an IdP (Okta, Entra ID, etc.).

const (
	scimUserSchema  = "urn:ietf:params:scim:schemas:core:2.0:User"
	scimListSchema  = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	scimPatchSchema = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	scimErrorSchema = "urn:ietf:params:scim:api:messages:2.0:Error"
)

type SCIMName struct {
	Formatted string `json:"formatted,omitempty"`
}

type SCIMEmail struct {
	Value   string `json:"value"`
	Primary bool   `json:"primary,omitempty"`
}

type SCIMUser struct {
	Schemas  []string    `json:"schemas"`
	ID       string      `json:"id,omitempty"`
	UserName string      `json:"userName"`
	Name     SCIMName    `json:"name,omitempty"`
	Emails   []SCIMEmail `json:"emails,omitempty"`
	Active   bool        `json:"active"`
	Meta     *SCIMMeta   `json:"meta,omitempty"`
}

type SCIMMeta struct {
	ResourceType string `json:"resourceType"`
}

type SCIMListResponse struct {
	Schemas      []string    `json:"schemas"`
	TotalResults int         `json:"totalResults"`
	Resources    []*SCIMUser `json:"Resources"`
}

type SCIMPatchOp struct {
	Schemas    []string           `json:"schemas"`
	Operations []SCIMPatchOpEntry `json:"Operations"`
}

type SCIMPatchOpEntry struct {
	Op    string      `json:"op"`
	Path  string      `json:"path"`
	Value interface{} `json:"value"`
}

// ToSCIMUser converts an internal user DTO to a SCIM resource.
func ToSCIMUser(u *UserDTO) *SCIMUser {
	return &SCIMUser{
		Schemas:  []string{scimUserSchema},
		ID:       u.ID.String(),
		UserName: u.Email,
		Name:     SCIMName{Formatted: u.Name},
		Emails:   []SCIMEmail{{Value: u.Email, Primary: true}},
		Active:   u.Status == "active",
		Meta:     &SCIMMeta{ResourceType: "User"},
	}
}

// ToSCIMList wraps user DTOs in a SCIM ListResponse.
func ToSCIMList(users []*UserDTO) *SCIMListResponse {
	resources := make([]*SCIMUser, 0, len(users))
	for _, u := range users {
		resources = append(resources, ToSCIMUser(u))
	}
	return &SCIMListResponse{
		Schemas:      []string{scimListSchema},
		TotalResults: len(resources),
		Resources:    resources,
	}
}

// SCIMEmailForCreate resolves the address a SCIM create/replace targets: the
// primary email if present, else userName (which IdPs conventionally set to
// the email). Returned lowercased and trimmed.
func SCIMEmailForCreate(in *SCIMUser) string {
	for _, e := range in.Emails {
		if e.Primary && e.Value != "" {
			return normalizeEmail(e.Value)
		}
	}
	if len(in.Emails) > 0 && in.Emails[0].Value != "" {
		return normalizeEmail(in.Emails[0].Value)
	}
	return normalizeEmail(in.UserName)
}

func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// PatchSetsActive interprets a SCIM PatchOp, returning the requested active
// state and whether the patch addressed it. IdPs deprovision users by
// patching active=false.
func PatchSetsActive(op *SCIMPatchOp) (active bool, addressed bool) {
	for _, entry := range op.Operations {
		if strings.EqualFold(entry.Op, "replace") &&
			(entry.Path == "active" || entry.Path == "") {
			switch v := entry.Value.(type) {
			case bool:
				return v, true
			case map[string]interface{}:
				if a, ok := v["active"].(bool); ok {
					return a, true
				}
			}
		}
	}
	return false, false
}

// ParseSCIMID validates a SCIM resource id.
func ParseSCIMID(id string) (uuid.UUID, error) {
	return uuid.Parse(id)
}
