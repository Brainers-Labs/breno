package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/application/platform"

	"github.com/google/uuid"
)

type fakeAdminUsers struct {
	getErr, updateErr, onboardingErr, cardErr, listErr error
}

func (f *fakeAdminUsers) GetUser(context.Context, uuid.UUID, uuid.UUID) (*platform.UserDTO, error) {
	return &platform.UserDTO{}, f.getErr
}
func (f *fakeAdminUsers) UpdateProfile(context.Context, uuid.UUID, uuid.UUID, string) (*platform.UserDTO, error) {
	return &platform.UserDTO{}, f.updateErr
}
func (f *fakeAdminUsers) CompleteOnboarding(context.Context, uuid.UUID) error { return f.onboardingErr }
func (f *fakeAdminUsers) CompleteCardTour(context.Context, uuid.UUID) error   { return f.cardErr }
func (f *fakeAdminUsers) ListUsers(context.Context, uuid.UUID) ([]*platform.UserDTO, error) {
	return []*platform.UserDTO{{}}, f.listErr
}
func (f *fakeAdminUsers) InviteUser(context.Context, string, string, string, uuid.UUID, uuid.UUID) (*platform.UserDTO, error) {
	return &platform.UserDTO{}, nil
}
func (f *fakeAdminUsers) UpdateRole(context.Context, uuid.UUID, uuid.UUID, string) error { return nil }
func (f *fakeAdminUsers) DeleteUser(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (f *fakeAdminUsers) CheckRoleChange(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (f *fakeAdminUsers) TransferOwnership(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func adminSelfRequest(t *testing.T, h *AdminHandler, fn func(http.ResponseWriter, *http.Request), method, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := withIdentity(httptest.NewRequest(method, "/", strings.NewReader(body)), uuid.New())
	fn(rec, req)
	return rec
}

func TestAdminHandler_SelfServicePaths(t *testing.T) {
	h := NewAdminHandler(&fakeAdminUsers{}, nil, nil, nil)
	cases := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
		body string
		want int
	}{
		{"get_me", h.GetMe, ``, http.StatusOK},
		{"update_me", h.UpdateMe, `{"name":"Ada"}`, http.StatusOK},
		{"onboarding", h.CompleteOnboarding, ``, http.StatusOK},
		{"card_tour", h.CompleteCardTour, ``, http.StatusOK},
		{"list_users", h.ListUsers, ``, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := adminSelfRequest(t, h, tc.fn, http.MethodGet, tc.body); rec.Code != tc.want {
				t.Fatalf("%s = %d: %s", tc.name, rec.Code, rec.Body)
			}
		})
	}
}

func TestAdminHandler_SelfServiceErrors(t *testing.T) {
	f := &fakeAdminUsers{
		getErr: errors.New("missing"), updateErr: errors.New("db"),
		onboardingErr: errors.New("db"), cardErr: errors.New("db"), listErr: errors.New("db"),
	}
	h := NewAdminHandler(f, nil, nil, nil)
	if rec := adminSelfRequest(t, h, h.GetMe, http.MethodGet, ``); rec.Code != http.StatusNotFound {
		t.Fatalf("get me error = %d", rec.Code)
	}
	for name, fn := range map[string]func(http.ResponseWriter, *http.Request){
		"update": h.UpdateMe, "onboarding": h.CompleteOnboarding,
		"card": h.CompleteCardTour, "list": h.ListUsers,
	} {
		if rec := adminSelfRequest(t, h, fn, http.MethodGet, `{"name":"Ada"}`); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s error = %d", name, rec.Code)
		}
	}
}
