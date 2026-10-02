// Package skills stores the organization's procedures as versioned skills
// (ADR-019, docs 02 §Skills): living procedures, not static prompts. A
// version is drafted (candidate), reviewed by an owner or admin, and only
// then used by agents; every version is kept, and any earlier one can be
// restored as a new version.
package skills

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// Version states.
const (
	StateCandidate  = "candidate"
	StateApproved   = "approved"
	StateRejected   = "rejected"
	StateSuperseded = "superseded"

	SourceManual = "manual"
	SourceTeach  = "teach"
	SourceRevert = "revert"
	// SourceLibrary: installed from the skill library; SourceUpload: written
	// as SKILL.md (typed or uploaded) in the web app.
	SourceLibrary = "library"
	SourceUpload  = "upload"

	StatusActive   = "active"
	StatusArchived = "archived"
)

// Step is one step of the procedure, optionally done with a tool.
type Step struct {
	Text string `json:"text"`
	Tool string `json:"tool,omitempty"` // a registered tool key, e.g. "jira:jira_issue_create"
}

// Content is what a skill says: the docs' fields.
type Content struct {
	Purpose              string   `json:"purpose"`
	Trigger              string   `json:"trigger"`
	RequiredContext      []string `json:"required_context"`
	RequiredTools        []string `json:"required_tools"`
	Steps                []Step   `json:"steps"`
	DecisionRules        []string `json:"decision_rules"`
	Exceptions           []string `json:"exceptions"`
	ApprovalPoints       []string `json:"approval_points"`
	ExpectedOutput       string   `json:"expected_output"`
	EvidenceRequirements []string `json:"evidence_requirements"`
	SuccessMetrics       []string `json:"success_metrics"`
	// BodyMD is a SKILL.md body: a version written as markdown instead of
	// structured steps (steps are then optional).
	BodyMD string `json:"body_md"`
}

// Version is one version of a skill.
type Version struct {
	ID            uuid.UUID      `json:"id"`
	SkillID       uuid.UUID      `json:"skill_id"`
	Version       int            `json:"version"`
	State         string         `json:"state"`
	Content                      // flattened
	Source        string         `json:"source"`
	SourceRef     map[string]any `json:"source_ref"`
	BasedOn       *int           `json:"based_on_version,omitempty"`
	CreatedBy     *uuid.UUID     `json:"created_by,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	ReviewedBy    *uuid.UUID     `json:"reviewed_by,omitempty"`
	ReviewedAt    *time.Time     `json:"reviewed_at,omitempty"`
	ReviewNote    string         `json:"review_note,omitempty"`
	LastValidated *time.Time     `json:"last_validated_at,omitempty"`
}

// Skill is a procedure with its approved and pending versions.
type Skill struct {
	ID              uuid.UUID  `json:"id"`
	OrgID           uuid.UUID  `json:"-"`
	Name            string     `json:"name"`
	OwnerID         *uuid.UUID `json:"owner_id,omitempty"`
	Category        string     `json:"category"`
	Description     string     `json:"description"`
	LibraryKey      string     `json:"library_key,omitempty"`
	Status          string     `json:"status"`
	ApprovedVersion *int       `json:"approved_version,omitempty"`
	LatestVersion   int        `json:"latest_version"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	// Filled on reads: the approved version and any open candidates.
	Approved   *Version   `json:"approved,omitempty"`
	Candidates []*Version `json:"candidates"`
}

// Errors.
var (
	ErrInvalid       = errors.New("invalid skill")
	ErrForbidden     = errors.New("only workspace owners and admins can approve, reject, restore or archive skills")
	ErrNotFound      = errors.New("skill not found")
	ErrNameTaken     = errors.New("a skill with that name already exists")
	ErrNotCandidate  = errors.New("only a draft (candidate) version can be approved or rejected")
	ErrNotApprovable = errors.New("that version can't be restored")
	ErrViewer        = errors.New("viewers can't draft skills")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func cleanList(in []string, max, maxLen int, field string) ([]string, error) {
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if utf8.RuneCountInString(s) > maxLen {
			return nil, invalid("%s entries must be at most %d characters", field, maxLen)
		}
		out = append(out, s)
	}
	if len(out) > max {
		return nil, invalid("at most %d %s", max, field)
	}
	return out, nil
}

// knownTool reports whether a tool key is registered: a Breno connector
// action or a workspace MCP tool key (whose enablement agents check again).
func knownTool(key string) bool {
	if actionpolicy.IsMCPToolKey(key) {
		return true
	}
	for _, t := range actionpolicy.Tools() {
		if t.Key == key {
			return true
		}
	}
	return false
}

// Normalize validates and trims content. Tools used in steps are added to
// the required tools.
func (c *Content) Normalize() error {
	c.Purpose = strings.TrimSpace(c.Purpose)
	if c.Purpose == "" || utf8.RuneCountInString(c.Purpose) > 1000 {
		return invalid("purpose must be 1–1,000 characters")
	}
	c.Trigger = strings.TrimSpace(c.Trigger)
	c.ExpectedOutput = strings.TrimSpace(c.ExpectedOutput)
	if utf8.RuneCountInString(c.Trigger) > 1000 || utf8.RuneCountInString(c.ExpectedOutput) > 2000 {
		return invalid("trigger or expected output is too long")
	}
	var err error
	lists := []struct {
		dst   *[]string
		name  string
		max   int
		maxLn int
	}{
		{&c.RequiredContext, "required context items", 20, 300},
		{&c.RequiredTools, "required tools", 20, 200},
		{&c.DecisionRules, "decision rules", 30, 500},
		{&c.Exceptions, "exceptions", 30, 500},
		{&c.ApprovalPoints, "approval points", 20, 500},
		{&c.EvidenceRequirements, "evidence requirements", 20, 300},
		{&c.SuccessMetrics, "success metrics", 20, 300},
	}
	for _, l := range lists {
		if *l.dst, err = cleanList(*l.dst, l.max, l.maxLn, l.name); err != nil {
			return err
		}
	}
	steps := []Step{}
	for _, s := range c.Steps {
		s.Text, s.Tool = strings.TrimSpace(s.Text), strings.TrimSpace(s.Tool)
		if s.Text == "" {
			continue
		}
		if utf8.RuneCountInString(s.Text) > 1000 {
			return invalid("steps must be at most 1,000 characters")
		}
		if s.Tool != "" && !contains(c.RequiredTools, s.Tool) {
			c.RequiredTools = append(c.RequiredTools, s.Tool)
		}
		steps = append(steps, s)
	}
	c.BodyMD = strings.TrimSpace(c.BodyMD)
	if utf8.RuneCountInString(c.BodyMD) > 64000 {
		return invalid("SKILL.md must be at most 64,000 characters")
	}
	if (c.BodyMD == "" && len(steps) == 0) || len(steps) > 50 {
		return invalid("a skill needs 1–50 steps, or a SKILL.md body")
	}
	c.Steps = steps
	for _, t := range c.RequiredTools {
		if !knownTool(t) {
			return invalid("%q isn't a registered tool", t)
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Render is the procedure as an agent reads it.
func (c *Content) Render(name string, version int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "SKILL %q (v%d)\nPurpose: %s\n", name, version, c.Purpose)
	if c.Trigger != "" {
		fmt.Fprintf(&b, "When: %s\n", c.Trigger)
	}
	section := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		b.WriteString(title + ":\n")
		for _, it := range items {
			b.WriteString("- " + it + "\n")
		}
	}
	if c.BodyMD != "" {
		section("Required context", c.RequiredContext)
		b.WriteString(c.BodyMD + "\n")
		section("Approval points (stop and propose; never act past these on your own)", c.ApprovalPoints)
		return b.String()
	}
	section("Required context", c.RequiredContext)
	b.WriteString("Procedure:\n")
	for i, s := range c.Steps {
		if s.Tool != "" {
			fmt.Fprintf(&b, "%d. %s [tool: %s]\n", i+1, s.Text, s.Tool)
		} else {
			fmt.Fprintf(&b, "%d. %s\n", i+1, s.Text)
		}
	}
	section("Decision rules", c.DecisionRules)
	section("Exceptions", c.Exceptions)
	section("Approval points (stop and propose; never act past these on your own)", c.ApprovalPoints)
	if c.ExpectedOutput != "" {
		fmt.Fprintf(&b, "Expected output: %s\n", c.ExpectedOutput)
	}
	section("Evidence required", c.EvidenceRequirements)
	return b.String()
}
