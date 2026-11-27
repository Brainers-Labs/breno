package http

import (
	"archive/zip"
	"bytes"
	"company-brain/api/internal/application/docattr"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/shared/response"
)

// Bulk-upload limits. Deliberately tighter than "whatever the client sends":
// a zip is attacker-controllable input, and every accepted entry costs an
// ingestion run plus a full AI pipeline job downstream.
const (
	maxBulkFiles     = 200
	maxBulkEntrySize = 10 << 20 // per file, matching the single-upload validator's 10 MB cap
)

// markdownExtensions gates what a bulk upload will ingest from a multi-file
// selection or a zip. Only text-note formats — this endpoint exists for
// "import my Obsidian/Notion export", not as a second general upload path.
var markdownExtensions = map[string]bool{".md": true, ".markdown": true, ".txt": true}

type bulkUploadResult struct {
	Filename   string `json:"filename"`
	Status     string `json:"status"` // "queued" | "rejected"
	DocumentID string `json:"document_id,omitempty"`
	Error      string `json:"error,omitempty"`
	Code       string `json:"code,omitempty"`
}

// UploadBulk handles POST /api/v1/documents/upload/bulk — a folder's worth of
// Markdown notes in one request, either as repeated multipart "files" fields
// or as a single .zip whose .md entries are expanded server-side. Each file
// becomes its own document through the exact same ingestion path as a single
// upload; per-file failures (duplicate content, plan cap) reject that file
// and never the batch.
func (h *DocumentHandler) UploadBulk(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 2<<30) // hard cap: 2 GiB per bulk request

	if err := r.ParseMultipartForm(maxUploadMemory); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "invalid multipart form data", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	var headers []*multipart.FileHeader
	if r.MultipartForm != nil {
		headers = append(headers, r.MultipartForm.File["files"]...)
		// A lone "file" field also works, so callers of the single-upload
		// endpoint can switch here without changing their form shape.
		headers = append(headers, r.MultipartForm.File["file"]...)
	}
	if len(headers) == 0 {
		response.Error(w, http.StatusBadRequest, "MISSING_FILES", "attach files under a 'files' form field (markdown files, or one zip of them)", nil)
		return
	}

	// Flatten the selection: zips expand to their markdown entries, loose
	// files pass through. Everything downstream sees plain named readers.
	type pendingFile struct {
		name string
		data []byte
	}
	var pending []pendingFile
	var results []bulkUploadResult

	for _, fh := range headers {
		if strings.EqualFold(path.Ext(fh.Filename), ".zip") {
			entries, err := expandMarkdownZip(fh)
			if err != nil {
				results = append(results, bulkUploadResult{Filename: fh.Filename, Status: "rejected", Error: err.Error(), Code: "BAD_ZIP"})
				continue
			}
			if len(entries) == 0 {
				results = append(results, bulkUploadResult{Filename: fh.Filename, Status: "rejected", Error: "no markdown files found in the archive", Code: "EMPTY_ZIP"})
				continue
			}
			for name, data := range entries {
				pending = append(pending, pendingFile{name: name, data: data})
			}
			continue
		}
		if !markdownExtensions[strings.ToLower(path.Ext(fh.Filename))] {
			results = append(results, bulkUploadResult{Filename: fh.Filename, Status: "rejected", Error: "only .md, .markdown, .txt or a .zip of them", Code: "UNSUPPORTED_TYPE"})
			continue
		}
		f, err := fh.Open()
		if err != nil {
			results = append(results, bulkUploadResult{Filename: fh.Filename, Status: "rejected", Error: "could not read file", Code: "READ_FAILED"})
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, maxBulkEntrySize+1))
		f.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		if err != nil || len(data) > maxBulkEntrySize {
			results = append(results, bulkUploadResult{Filename: fh.Filename, Status: "rejected", Error: "file exceeds the 10 MB per-file limit", Code: "TOO_LARGE"})
			continue
		}
		pending = append(pending, pendingFile{name: fh.Filename, data: data})
	}

	if len(pending) > maxBulkFiles {
		response.Error(w, http.StatusBadRequest, "TOO_MANY_FILES",
			"a bulk import is capped at 200 files per request — split the import and try again", nil)
		return
	}

	// A bulk import (Markdown files, an Obsidian/Notion zip) belongs to the
	// importing user; visibility applies to every file in the batch.
	vis, ok := docattr.NormalizeVisibility(r.FormValue("visibility"))
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_VISIBILITY", "visibility must be 'workspace' or 'private'", nil)
		return
	}
	ctx = docattr.WithSourceType(docattr.WithVisibility(ctx, vis), docattr.SourceImport)

	queued := 0
	for _, pf := range pending {
		// The plan cap is per document, checked as each one lands — the same
		// behavior as uploading the files one at a time, so a batch cannot
		// smuggle past the limit, and everything under the cap still imports.
		if allowed, _, err := h.meterSvc.CheckCap(ctx, orgID, "upload"); err != nil {
			h.log.Error("bulk upload: failed to check upload cap", "error", err, "org_id", orgID)
		} else if !allowed {
			results = append(results, bulkUploadResult{Filename: pf.name, Status: "rejected", Error: planLimitMessage, Code: "PLAN_LIMIT"})
			continue
		}

		src := sources.NewUploadSource(orgID, pf.name, "text/markdown", int64(len(pf.data)), bytes.NewReader(pf.data))
		result, err := h.ingestionSvc.Ingest(ctx, src)
		if err != nil {
			results = append(results, bulkUploadResult{Filename: pf.name, Status: "rejected", Error: err.Error(), Code: "INGESTION_FAILED"})
			continue
		}
		queued++
		results = append(results, bulkUploadResult{Filename: pf.name, Status: "queued", DocumentID: result.ID})
	}

	response.JSON(w, http.StatusAccepted, map[string]interface{}{
		"queued":   queued,
		"rejected": len(results) - queued,
		"results":  results,
	}, nil)
}

// expandMarkdownZip reads a zip upload fully into memory and returns its
// markdown entries. Directory structure is flattened into the filename's
// base — the library has no folders, and "Notes/Work/1:1s.md" importing as
// "1:1s.md" is what the exporting user expects to find in their grid.
func expandMarkdownZip(fh *multipart.FileHeader) (map[string][]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()

	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}

	entries := map[string][]byte{}
	for _, entry := range zr.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		base := path.Base(entry.Name)
		if !markdownExtensions[strings.ToLower(path.Ext(base))] || strings.HasPrefix(base, ".") {
			continue // skip non-markdown and hidden files (.DS_Store, ._resource forks)
		}
		if entry.UncompressedSize64 > maxBulkEntrySize {
			continue // one oversized note shouldn't sink the archive; it just isn't imported
		}
		rc, err := entry.Open()
		if err != nil {
			continue
		}
		// LimitReader guards against a lying zip header (decompression bomb):
		// the declared size is attacker-controlled, the read cap is not.
		data, err := io.ReadAll(io.LimitReader(rc, maxBulkEntrySize+1))
		rc.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		if err != nil || len(data) > maxBulkEntrySize {
			continue
		}
		// Duplicate base names across folders keep the last one distinct by
		// prefixing the parent folder rather than silently overwriting.
		if _, exists := entries[base]; exists {
			parent := path.Base(path.Dir(entry.Name))
			base = parent + " - " + base
		}
		entries[base] = data
	}
	return entries, nil
}
