package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"company-brain/api/internal/application/portability"
)

// ErrNotThisFormat: the bytes are not what the adapter was asked to read. It is
// returned by the detectors as well as the adapters, so auto-detection can try
// the next candidate rather than reporting a failure.
var ErrNotThisFormat = errors.New("not this format")

// ErrForeignSchema: a Breno archive written by a newer build. Refused by name
// rather than half-read (docs/api/export-format.md §6).
var ErrForeignSchema = errors.New("unsupported archive schema")

// ReadBrenoV2 reads a Breno ZIP archive, verifying it before it reads a single
// item. The verification is not optional: an archive that fails it is refused
// whole, because a partially-trusted import is worse than none.
func ReadBrenoV2(r *Reader) (*Archive, error) {
	if !r.Has(portability.BundleName) {
		return nil, fmt.Errorf("%w: no %s in the archive", ErrNotThisFormat, portability.BundleName)
	}
	if err := r.VerifyChecksums(); err != nil {
		return nil, err
	}
	raw, err := r.ReadAll(portability.BundleName)
	if err != nil {
		return nil, err
	}
	var probe struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("%w: %s is not valid JSON", ErrNotThisFormat, portability.BundleName)
	}
	if probe.Schema != portability.SchemaV2 {
		return nil, fmt.Errorf("%w: %q (this build reads %s)", ErrForeignSchema, probe.Schema, portability.SchemaV2)
	}

	var bundle portability.BundleV2
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return nil, fmt.Errorf("read %s: %w", portability.BundleName, err)
	}

	a := &Archive{
		Format:          FormatBreno,
		SourceWorkspace: WorkspaceRef{ID: bundle.Workspace.ID, Name: bundle.Workspace.Name},
		Warnings:        r.Warnings(),
	}
	if b, err := r.ReadAll(portability.MemoryFile); err == nil {
		a.Memory = b
	}
	if b, err := r.ReadAll(portability.DecisionsFile); err == nil {
		a.Decisions = b
	}
	if b, err := r.ReadAll(portability.EntitiesFile); err == nil {
		a.Entities = b
	}
	if b, err := r.ReadAll(portability.RelationshipsFile); err == nil {
		a.Relationships = b
	}

	// Old id → new SourceKey, so a wikilink or a version path can be resolved
	// after every item is known.
	for i := range bundle.Items {
		item := &bundle.Items[i]
		out := Item{
			SourceKey:         sourceKeyOf(bundle.Workspace.ID, item.ID),
			SourceWorkspaceID: bundle.Workspace.ID,
			SourceItemID:      item.ID,
			Title:             normaliseTitle(item.Title),
			SourceType:        item.SourceType,
			OriginalFilename:  item.OriginalFilename,
			MimeType:          item.MimeType,
			SizeBytes:         item.SizeBytes,
			CreatedAt:         item.CreatedAt,
			UpdatedAt:         item.UpdatedAt,
			Visibility:        item.Visibility,
			Sensitivity:       item.Sensitivity,
			SpaceName:         item.Space.Name,
			OwnerEmail:        strings.TrimSpace(item.CreatedBy.Email),
			Tags:              dedupeStrings(item.Tags),
			Collections:       dedupeStrings(item.Collections),
		}
		if item.Provenance != nil {
			out.Provenance = &Provenance{
				Provider:        item.Provenance.Provider,
				ConnectionName:  item.Provenance.ConnectionName,
				URL:             item.Provenance.URL,
				Author:          item.Provenance.Author,
				ExternalID:      item.Provenance.ExternalID,
				SourceCreatedAt: item.Provenance.SourceCreatedAt,
				SourceUpdatedAt: item.Provenance.SourceUpdatedAt,
			}
		}

		text, clipped, err := readTextMember(r, item.TextPath)
		if err != nil {
			return nil, fmt.Errorf("item %s: %w", item.Title, err)
		}
		if clipped {
			a.warn(item.Title, "text was longer than the %d-byte limit and was truncated", MaxItemTextBytes)
		}
		out.Text = text

		if item.FilePath != "" {
			b, err := r.ReadAll(item.FilePath)
			if err != nil {
				return nil, fmt.Errorf("item %s: %w", item.Title, err)
			}
			name := item.OriginalFilename
			if name == "" {
				name = pathBase(item.FilePath)
			}
			out.File = &File{Name: name, MimeType: item.MimeType, Bytes: b}
		}

		for _, v := range item.Versions {
			vtext, _, err := readTextMember(r, v.TextPath)
			if err != nil {
				return nil, fmt.Errorf("item %s version %d: %w", item.Title, v.Version, err)
			}
			out.Versions = append(out.Versions, Version{
				Number:        v.Version,
				CreatedAt:     v.CreatedAt,
				EditedByEmail: strings.TrimSpace(v.EditedBy.Email),
				Text:          vtext,
			})
		}
		a.Items = append(a.Items, out)
	}
	return a, nil
}

// readTextMember reads one Markdown member, allowing for an archive whose
// manifest points at a path that is not there — which is a corrupt archive, not
// an unsafe one, so it names the path it wanted.
func readTextMember(r *Reader, path string) (string, bool, error) {
	if path == "" {
		return "", false, nil
	}
	s, clipped, err := r.ReadString(path)
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", path, err)
	}
	// The member carries YAML front matter the manifest already states as
	// fields; the body is the text. Dropping it here keeps the imported text
	// from growing a second copy of metadata the item already has.
	_, body := frontMatter(s)
	return strings.TrimSpace(body), clipped, nil
}

// sourceKeyOf is the identity of an item inside a Breno workspace.
func sourceKeyOf(workspaceID, itemID string) string {
	return workspaceID + ":" + itemID
}

// ReadBrenoV1 reads the pre-v2 JSON bundle (`bundle_version: "1.0"`). It is
// lossy by construction — no files, tags, provenance or versions — and nothing
// is invented for what it does not carry.
func ReadBrenoV1(data []byte) (*Archive, error) {
	var probe struct {
		BundleVersion string `json:"bundle_version"`
		Schema        string `json:"schema"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("%w: not JSON", ErrNotThisFormat)
	}
	if probe.Schema != "" {
		// v2 as a bare file rather than an archive: readable, minus the
		// members its item paths point at, which are simply absent.
		return readBareV2(data)
	}
	if probe.BundleVersion == "" {
		return nil, fmt.Errorf("%w: no bundle_version", ErrNotThisFormat)
	}
	var bundle portability.Bundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("read v1 bundle: %w", err)
	}
	a := &Archive{Format: FormatBreno, SourceWorkspace: WorkspaceRef{ID: bundle.Source.OrgID}}
	for _, d := range bundle.Documents {
		text := strings.TrimSpace(d.Content)
		if text == "" {
			continue
		}
		clipped := false
		if text, clipped = clipText(text); clipped {
			a.warn(d.Title, "text was truncated to the %d-byte limit", MaxItemTextBytes)
		}
		// v1 carries no ids at all, so identity has to come from the content.
		// Hashing title and body makes re-importing the same v1 file a no-op
		// and importing a changed one an update, which is the best a format
		// without ids allows.
		sum := sha256.Sum256([]byte(d.Title + "\x00" + text))
		id := "v1-" + hex.EncodeToString(sum[:16])
		a.Items = append(a.Items, Item{
			SourceKey:    id,
			SourceItemID: id,
			Title:        normaliseTitle(d.Title),
			Text:         text,
			SourceType:   "import",
			CreatedAt:    d.CreatedAt,
		})
	}
	if len(a.Items) == 0 {
		return nil, fmt.Errorf("%w: v1 bundle has no documents with content", ErrNotThisFormat)
	}
	return a, nil
}

// readBareV2 reads a v2 manifest handed over as a plain file instead of an
// archive. Its members cannot be present, so item text is absent too; the items
// are still imported with their metadata, which is what a manifest is.
func readBareV2(data []byte) (*Archive, error) {
	var bundle portability.BundleV2
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("read %s: %w", portability.BundleName, err)
	}
	a := &Archive{
		Format:          FormatBreno,
		SourceWorkspace: WorkspaceRef{ID: bundle.Workspace.ID, Name: bundle.Workspace.Name},
	}
	for i := range bundle.Items {
		item := &bundle.Items[i]
		a.Items = append(a.Items, Item{
			SourceKey:         sourceKeyOf(bundle.Workspace.ID, item.ID),
			SourceWorkspaceID: bundle.Workspace.ID,
			SourceItemID:      item.ID,
			Title:             normaliseTitle(item.Title),
			SourceType:        item.SourceType,
			CreatedAt:         item.CreatedAt,
			UpdatedAt:         item.UpdatedAt,
			Visibility:        item.Visibility,
			Sensitivity:       item.Sensitivity,
			SpaceName:         item.Space.Name,
			OwnerEmail:        strings.TrimSpace(item.CreatedBy.Email),
			Tags:              dedupeStrings(item.Tags),
			Collections:       dedupeStrings(item.Collections),
		})
	}
	if len(a.Items) == 0 {
		return nil, fmt.Errorf("%w: %s has no items", ErrNotThisFormat, portability.BundleName)
	}
	a.warn("", "this file is a manifest without its archive, so item text and files are absent")
	return a, nil
}

// DetectBrenoJSON reports whether a plain (non-ZIP) file is a Breno bundle,
// and which version.
func DetectBrenoJSON(data []byte) (format string, ok bool) {
	var probe struct {
		Schema        string `json:"schema"`
		BundleVersion string `json:"bundle_version"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return "", false
	}
	switch {
	case probe.Schema == portability.SchemaV2:
		return FormatBreno, true
	case probe.BundleVersion != "":
		return FormatBreno, true
	default:
		return "", false
	}
}

// pathBase returns the last segment of an archive path.
func pathBase(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}
