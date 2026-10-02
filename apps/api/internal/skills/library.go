package skills

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// The skill library: SKILL.md files shipped with Breno (library/<key>.md,
// front matter + markdown body) and toolkits that bundle them. Installing
// one creates a workspace skill from it — approved right away when an owner,
// super admin or admin installs it (installing is their review), otherwise
// as a draft waiting for one. Only approved skills reach agents.

//go:embed library/*.md library/toolkits.json
var libraryFS embed.FS

// LibrarySkill is one library entry.
type LibrarySkill struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Tag         string `json:"tag"`
	Body        string `json:"body,omitempty"`
	// This workspace's copy, if installed.
	InstalledSkillID *uuid.UUID `json:"installed_skill_id,omitempty"`
	InstalledState   string     `json:"installed_state,omitempty"` // approved | draft
}

// Toolkit bundles library skills.
type Toolkit struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Cover       string   `json:"cover"`
	Skills      []string `json:"skills"`
	Installed   int      `json:"installed"`
}

var (
	libOnce     sync.Once
	libSkills   []LibrarySkill
	libToolkits []Toolkit
)

// ParseSkillMD splits a SKILL.md into its front matter fields and body.
func ParseSkillMD(src string) (fields map[string]string, body string) {
	fields = map[string]string{}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(src, "---\n") {
		return fields, strings.TrimSpace(src)
	}
	rest := src[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return fields, strings.TrimSpace(src)
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok {
			fields[strings.TrimSpace(strings.ToLower(k))] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	body = rest[end+4:]
	if i := strings.Index(body, "\n"); i >= 0 {
		body = body[i+1:]
	} else {
		body = ""
	}
	return fields, strings.TrimSpace(body)
}

func loadLibrary() {
	libOnce.Do(func() {
		entries, _ := fs.ReadDir(libraryFS, "library")
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			raw, err := libraryFS.ReadFile(path.Join("library", e.Name()))
			if err != nil {
				continue
			}
			f, body := ParseSkillMD(string(raw))
			libSkills = append(libSkills, LibrarySkill{
				Key: strings.TrimSuffix(e.Name(), ".md"), Name: f["name"], Description: f["description"],
				Category: f["category"], Tag: f["tag"], Body: body,
			})
		}
		sort.Slice(libSkills, func(i, j int) bool { return libSkills[i].Name < libSkills[j].Name })
		raw, _ := libraryFS.ReadFile("library/toolkits.json")
		_ = json.Unmarshal(raw, &libToolkits)
	})
}

func librarySkill(key string) (LibrarySkill, bool) {
	loadLibrary()
	for _, s := range libSkills {
		if s.Key == key {
			return s, true
		}
	}
	return LibrarySkill{}, false
}

// Library lists the library with this workspace's install state.
func (s *Service) Library(ctx context.Context, orgID uuid.UUID) ([]LibrarySkill, []Toolkit, error) {
	loadLibrary()
	installed, err := s.repo.LibraryInstalls(ctx, orgID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]LibrarySkill, 0, len(libSkills))
	for _, ls := range libSkills {
		ls.Body = ""
		if in, ok := installed[ls.Key]; ok {
			id := in.id
			ls.InstalledSkillID = &id
			ls.InstalledState = "draft"
			if in.approved {
				ls.InstalledState = "approved"
			}
		}
		out = append(out, ls)
	}
	kits := make([]Toolkit, 0, len(libToolkits))
	for _, k := range libToolkits {
		k.Installed = 0
		for _, key := range k.Skills {
			if _, ok := installed[key]; ok {
				k.Installed++
			}
		}
		kits = append(kits, k)
	}
	return out, kits, nil
}

// LibraryEntry returns one entry with its SKILL.md body.
func (s *Service) LibraryEntry(key string) (*LibrarySkill, error) {
	ls, ok := librarySkill(key)
	if !ok {
		return nil, ErrNotFound
	}
	return &ls, nil
}

// Install adds a library skill to the workspace (idempotent).
func (s *Service) Install(ctx context.Context, a Actor, key string) (*Skill, error) {
	ls, ok := librarySkill(key)
	if !ok {
		return nil, ErrNotFound
	}
	installed, err := s.repo.LibraryInstalls(ctx, a.OrgID)
	if err != nil {
		return nil, err
	}
	if in, ok := installed[key]; ok {
		return s.repo.Get(ctx, a.OrgID, in.id)
	}
	sk, err := s.Draft(ctx, a, nil, DraftInput{
		Name: ls.Name, Category: ls.Category, Description: ls.Description, LibraryKey: ls.Key,
		Content: Content{Purpose: ls.Description, BodyMD: ls.Body},
		Source:  SourceLibrary, SourceRef: map[string]any{"library_key": ls.Key},
	})
	if errors.Is(err, ErrNameTaken) {
		return nil, invalid("a skill named %q already exists in this workspace", ls.Name)
	}
	if err != nil {
		return nil, err
	}
	if a.canReview() && len(sk.Candidates) > 0 {
		return s.Review(ctx, a, sk.ID, sk.Candidates[0].Version, true, "installed from the skill library")
	}
	return sk, nil
}

// InstallToolkit installs every skill in a toolkit.
func (s *Service) InstallToolkit(ctx context.Context, a Actor, key string) ([]*Skill, error) {
	loadLibrary()
	for _, k := range libToolkits {
		if k.Key != key {
			continue
		}
		out := []*Skill{}
		for _, sk := range k.Skills {
			got, err := s.Install(ctx, a, sk)
			if err != nil {
				return out, err
			}
			out = append(out, got)
		}
		return out, nil
	}
	return nil, ErrNotFound
}

func cleanMeta(in DraftInput) (SkillMeta, error) {
	m := SkillMeta{Category: strings.TrimSpace(in.Category), Description: strings.TrimSpace(in.Description), LibraryKey: in.LibraryKey}
	if utf8.RuneCountInString(m.Category) > 60 {
		return m, invalid("category must be at most 60 characters")
	}
	if utf8.RuneCountInString(m.Description) > 280 {
		return m, invalid("description must be at most 280 characters")
	}
	return m, nil
}

type install struct {
	id       uuid.UUID
	approved bool
}

// LibraryInstalls maps library keys to this workspace's active copies.
func (r *Repository) LibraryInstalls(ctx context.Context, orgID uuid.UUID) (map[string]install, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT library_key, id, approved_version IS NOT NULL FROM skills
		WHERE org_id = $1 AND library_key <> '' AND status = 'active'`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]install{}
	for rows.Next() {
		var k string
		var in install
		if err := rows.Scan(&k, &in.id, &in.approved); err != nil {
			return nil, err
		}
		out[k] = in
	}
	return out, rows.Err()
}

// SetMeta updates a skill's category and description.
func (r *Repository) SetMeta(ctx context.Context, orgID, id uuid.UUID, m SkillMeta) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tag, err := r.pool.Exec(ctx, `UPDATE skills SET category = $3, description = $4, updated_at = NOW() WHERE org_id = $1 AND id = $2`,
		orgID, id, m.Category, m.Description)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
