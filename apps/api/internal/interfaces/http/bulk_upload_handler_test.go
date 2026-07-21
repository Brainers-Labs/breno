package http

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// buildZip assembles an in-memory zip from name→content pairs, in insertion
// order.
func buildZip(t *testing.T, entries [][2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			t.Fatalf("zip write: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

// multipartWithFiles builds a multipart body with each file under the
// "files" field.
func multipartWithFiles(t *testing.T, files [][2]string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range files {
		fw, err := mw.CreateFormFile("files", f[0])
		if err != nil {
			t.Fatalf("form file: %v", err)
		}
		if _, err := fw.Write([]byte(f[1])); err != nil {
			t.Fatalf("form write: %v", err)
		}
	}
	mw.Close()
	return &buf, mw.FormDataContentType()
}

func TestUploadBulk_RequiresIdentity(t *testing.T) {
	h := newTestDocumentHandler(nil)
	body, ct := multipartWithFiles(t, [][2]string{{"a.md", "# A"}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload/bulk", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()

	h.UploadBulk(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestUploadBulk_MissingFiles(t *testing.T) {
	h := newTestDocumentHandler(nil)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.Close()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload/bulk", &buf), uuid.New())
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	h.UploadBulk(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 with no files attached, got %d", rec.Code)
	}
}

// A non-markdown file must be rejected per-file — never ingested, never
// sinking the rest of the batch. Since only rejected files are present here,
// the request succeeds with zero queued and the handler never reaches the
// (nil) ingestion service.
func TestUploadBulk_RejectsNonMarkdownFilesIndividually(t *testing.T) {
	h := newTestDocumentHandler(nil)
	body, ct := multipartWithFiles(t, [][2]string{{"malware.exe", "MZ"}, {"photo.png", "PNG"}})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload/bulk", body), uuid.New())
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()

	h.UploadBulk(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 with per-file rejections, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			Queued   int                `json:"queued"`
			Rejected int                `json:"rejected"`
			Results  []bulkUploadResult `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Queued != 0 || resp.Data.Rejected != 2 {
		t.Errorf("queued=%d rejected=%d, want 0/2", resp.Data.Queued, resp.Data.Rejected)
	}
	for _, r := range resp.Data.Results {
		if r.Code != "UNSUPPORTED_TYPE" {
			t.Errorf("%s: code=%q, want UNSUPPORTED_TYPE", r.Filename, r.Code)
		}
	}
}

func TestUploadBulk_RejectsAnUnreadableZip(t *testing.T) {
	h := newTestDocumentHandler(nil)
	body, ct := multipartWithFiles(t, [][2]string{{"export.zip", "this is not a zip archive"}})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload/bulk", body), uuid.New())
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()

	h.UploadBulk(rec, req)
	if !strings.Contains(rec.Body.String(), "BAD_ZIP") {
		t.Errorf("expected a BAD_ZIP per-file rejection, got: %s", rec.Body.String())
	}
}

func TestUploadBulk_RejectsAZipWithNoMarkdown(t *testing.T) {
	h := newTestDocumentHandler(nil)
	zipData := buildZip(t, [][2]string{{"photo.png", "PNG"}, {"data.csv", "a,b"}})
	body, ct := multipartWithFiles(t, [][2]string{{"export.zip", string(zipData)}})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/documents/upload/bulk", body), uuid.New())
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()

	h.UploadBulk(rec, req)
	if !strings.Contains(rec.Body.String(), "EMPTY_ZIP") {
		t.Errorf("expected an EMPTY_ZIP rejection, got: %s", rec.Body.String())
	}
}

// ─── expandMarkdownZip (pure zip → files logic) ──────────────────────────────

func expandFromBytes(t *testing.T, zipData []byte) map[string][]byte {
	t.Helper()
	// Route the bytes through a real multipart.FileHeader, matching how the
	// handler calls it.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("files", "export.zip")
	_, _ = fw.Write(zipData)
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/x", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if err := req.ParseMultipartForm(32 << 20); err != nil {
		t.Fatalf("parse form: %v", err)
	}
	fh := req.MultipartForm.File["files"][0]

	entries, err := expandMarkdownZip(fh)
	if err != nil {
		t.Fatalf("expandMarkdownZip: %v", err)
	}
	return entries
}

func TestExpandMarkdownZip_KeepsMarkdownSkipsTheRest(t *testing.T) {
	zipData := buildZip(t, [][2]string{
		{"notes/alpha.md", "# Alpha"},
		{"notes/beta.markdown", "# Beta"},
		{"notes/gamma.txt", "Gamma"},
		{"assets/image.png", "PNG"},
		{"notes/.DS_Store", "junk"},
		{"notes/", ""}, // a directory entry
	})
	entries := expandFromBytes(t, zipData)

	if len(entries) != 3 {
		t.Fatalf("expected exactly the 3 text-note entries, got %d: %v", len(entries), keysOf(entries))
	}
	if string(entries["alpha.md"]) != "# Alpha" {
		t.Errorf("alpha.md content = %q", entries["alpha.md"])
	}
}

func TestExpandMarkdownZip_FlattensFoldersIntoBaseNames(t *testing.T) {
	zipData := buildZip(t, [][2]string{{"Deep/Nested/Folders/note.md", "content"}})
	entries := expandFromBytes(t, zipData)
	if _, ok := entries["note.md"]; !ok {
		t.Errorf("expected the folder path to flatten to the base name, got %v", keysOf(entries))
	}
}

func TestExpandMarkdownZip_DisambiguatesDuplicateBaseNames(t *testing.T) {
	zipData := buildZip(t, [][2]string{
		{"Work/todo.md", "work list"},
		{"Home/todo.md", "home list"},
	})
	entries := expandFromBytes(t, zipData)
	if len(entries) != 2 {
		t.Fatalf("expected both same-named notes to survive, got %d: %v", len(entries), keysOf(entries))
	}
	if string(entries["todo.md"]) != "work list" {
		t.Errorf("first-seen todo.md should keep the plain name, got %q", entries["todo.md"])
	}
	if string(entries["Home - todo.md"]) != "home list" {
		t.Errorf("the duplicate should carry its parent folder, got %v", keysOf(entries))
	}
}

func keysOf(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
