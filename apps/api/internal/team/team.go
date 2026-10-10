// Package team publishes what each workspace role can do. The matrix is a
// description of rules enforced elsewhere on the server (actionpolicy.
// IsManager, the RBAC permissions behind /users, owner-only billing, the
// role-rank checks in platform.CheckRoleChange, spaces.WriteRule and
// middleware.RequireManager for knowledge and sources); it is kept next to
// them in code review, and the UI only renders it.
package team

import (
	"net/http"

	"company-brain/api/internal/shared/httpx"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
)

// Role is a membership role and what it's for.
type Role struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Row is one capability group: access per role (all | some | none).
type Row struct {
	Group  string            `json:"group"`
	Detail string            `json:"detail"`
	Access map[string]string `json:"access"`
}

var roles = []Role{
	{"owner", "Owner", "Full control, including billing, plans, and ownership transfer. One per workspace."},
	{"super_admin", "Super admin", "Everything except billing — appointed by the owner. Can promote members to admin."},
	{"admin", "Admin", "Runs the workspace: sources, settings, and team roles below admin."},
	{"member", "Member", "Adds, organizes and searches knowledge, and sees billing activity."},
	{"viewer", "Viewer", "Read-only access to the workspace."},
}

func row(group, detail, owner, super, admin, member, viewer string) Row {
	return Row{group, detail, map[string]string{"owner": owner, "super_admin": super, "admin": admin, "member": member, "viewer": viewer}}
}

var matrix = []Row{
	row("Knowledge", "Everyone but viewers adds items and creates spaces. Members change items they can read outside spaces or in spaces where they're an owner or contributor, and delete items in those spaces; anyone but a viewer can delete (and restore from the trash) items they added. An item's owner or a manager sets its sensitivity and can make it private — private items are visible to their owner only, managers included. Managers change and delete any item they can read, and run cleanup, merges and discovery. Deleted items stay in the trash for 30 days, then are purged unless the workspace is under legal hold; an item's owner or a manager can also delete it from the trash for good, right away. Viewers search, read and ask", "all", "all", "all", "some", "some"),
	row("Agents", "Members run agents and launch their own tasks; managers create, change and pause them", "all", "all", "all", "some", "none"),
	row("Sources", "Connect, configure, sync and remove sources (managers); everyone sees which are connected and their status", "all", "all", "all", "some", "some"),
	row("Workflows", "Build workflows and decide approvals routed to managers", "all", "all", "all", "none", "none"),
	row("Team", "Invite and remove people; admins manage roles below admin, super admins up to admin", "all", "all", "all", "none", "none"),
	row("Billing", "Buy credits and change auto top-up (owner); everyone else sees balance and activity", "all", "some", "some", "some", "some"),
	row("Routines", "Members create and change their own routines; managers change any", "all", "all", "all", "some", "none"),
}

var notes = []string{
	"Billing changes and ownership transfer are always owner-only.",
	"Only the owner can appoint or remove a super admin.",
}

// Handler serves /team.
type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

func (h *Handler) RegisterRoutes(r chi.Router) { r.Get("/roles", h.Roles) }

func (h *Handler) Roles(w http.ResponseWriter, r *http.Request) {
	a, ok := httpx.ActorFrom(w, r)
	if !ok {
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"roles": roles, "matrix": matrix, "notes": notes, "my_role": a.Role}, nil)
}
