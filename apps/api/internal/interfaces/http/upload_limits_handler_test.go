package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUploadLimits_ReportsSizeFormatsAndCapabilities(t *testing.T) {
	h := NewUploadLimitsHandler(false, true)
	w := httptest.NewRecorder()
	h.Get(w, httptest.NewRequest(http.MethodGet, "/documents/upload/limits", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp struct {
		Data struct {
			MaxFileMB  int      `json:"max_file_mb"`
			Extensions []string `json:"extensions"`
			Formats    []struct {
				Label     string `json:"label"`
				Available bool   `json:"available"`
			} `json:"formats"`
			Capabilities map[string]bool `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data.MaxFileMB != 25 {
		t.Errorf("max_file_mb = %d, want 25", resp.Data.MaxFileMB)
	}
	avail := map[string]bool{}
	for _, f := range resp.Data.Formats {
		avail[f.Label] = f.Available
	}
	if avail["MP3"] || !avail["PNG"] || !avail["PowerPoint"] {
		t.Errorf("availability = %v; audio needs transcription (off), images need vision (on)", avail)
	}
	if resp.Data.Capabilities["audio_transcription"] || !resp.Data.Capabilities["scanned_pdf_ocr"] {
		t.Errorf("capabilities = %v", resp.Data.Capabilities)
	}
}
