package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-pdf/fpdf"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/infrastructure/extractor"
)

type recordingEvRepo struct {
	mockEvRepo
	texts []string
	metas []string
}

func (r *recordingEvRepo) Create(ctx context.Context, ev *entities.Evidence) error {
	r.texts = append(r.texts, ev.ExtractedText)
	r.metas = append(r.metas, ev.Metadata)
	return nil
}

func textPDF(t *testing.T, line string) []byte {
	t.Helper()
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Quarterly safety report", true)
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 12)
	pdf.Cell(0, 10, line)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// linkTestService wires a CaptureService to an httptest server: loopback is
// allowed (the SSRF guard is replaced) and the server's client is used.
func linkTestService(t *testing.T, srv *httptest.Server) (*CaptureService, *mockDocRepo, *mockJobRepo, *recordingEvRepo) {
	t.Helper()
	docRepo, jobRepo, evRepo := &mockDocRepo{}, &mockJobRepo{}, &recordingEvRepo{}
	svc := NewCaptureService(docRepo, evRepo, jobRepo, &spyMeter{capAllowed: true}, &mockTranscriber{},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	reg := extractor.NewRegistry()
	reg.Register(extractor.NewTextExtractor())
	reg.Register(extractor.NewPdfExtractor())
	reg.Register(extractor.NewCSVExtractor())
	svc.SetExtractors(reg)
	svc.newClient = func(timeout time.Duration) *http.Client {
		c := srv.Client()
		c.Timeout = timeout
		return c
	}
	svc.checkURL = func(*url.URL) error { return nil }
	return svc, docRepo, jobRepo, evRepo
}

func TestCapture_PDFLinkGoesThroughFileExtractor(t *testing.T) {
	pdfBytes := textPDF(t, "Forklift inspections are due every Monday")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No extension in the path: only the Content-Type says it's a PDF.
		w.Header().Set("Content-Type", "application/pdf")
		if r.Method == http.MethodGet {
			_, _ = w.Write(pdfBytes)
		}
	}))
	defer srv.Close()
	svc, docRepo, _, evRepo := linkTestService(t, srv)

	doc, _, err := svc.QueueCapture(context.Background(), "org", srv.URL+"/download?id=7", "detailed", nil)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}
	if err := svc.ProcessCapture(context.Background(), doc); err != nil {
		t.Fatalf("process: %v", err)
	}
	if len(evRepo.texts) != 1 || !strings.Contains(evRepo.texts[0], "Forklift inspections are due every Monday") {
		t.Fatalf("evidence = %q, want the PDF's text", evRepo.texts)
	}
	if strings.Contains(evRepo.texts[0], "%PDF") {
		t.Error("raw PDF bytes were stored as text")
	}
	if !strings.Contains(evRepo.metas[0], `"mode":"file"`) {
		t.Errorf("mode = %s, want file", evRepo.metas[0])
	}
	if docRepo.docs[0].Title != "Quarterly safety report" {
		t.Errorf("title = %q, want the PDF's title", docRepo.docs[0].Title)
	}
}

func TestCapture_CSVLinkByContentType(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		_, _ = io.WriteString(w, "region,revenue\nEMEA,120\n")
	}))
	defer srv.Close()
	svc, _, _, evRepo := linkTestService(t, srv)
	doc, _, err := svc.QueueCapture(context.Background(), "org", srv.URL+"/export", "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessCapture(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(evRepo.texts[0], "| EMEA | 120 |") {
		t.Errorf("text = %q", evRepo.texts[0])
	}
}

func TestCapture_HTMLLinkStillUsesReadability(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head><title>Field notes</title></head><body><article><h1>Field notes</h1><p>`+strings.Repeat("The pump station needs a new valve before winter. ", 20)+`</p></article></body></html>`)
	}))
	defer srv.Close()
	svc, _, _, evRepo := linkTestService(t, srv)
	doc, _, err := svc.QueueCapture(context.Background(), "org", srv.URL+"/notes", "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessCapture(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(evRepo.metas[0], `"mode":"article"`) || !strings.Contains(evRepo.texts[0], "pump station") {
		t.Errorf("meta=%s text=%q", evRepo.metas[0], evRepo.texts[0])
	}
}

func TestCapture_UnsupportedTypeIs422BeforeQueueing(t *testing.T) {
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets.Add(1)
		}
		w.Header().Set("Content-Type", "application/zip")
	}))
	defer srv.Close()
	svc, docRepo, jobRepo, _ := linkTestService(t, srv)

	_, _, err := svc.QueueCapture(context.Background(), "org", srv.URL+"/archive", "detailed", nil)
	if !IsUnsupportedContent(err) {
		t.Fatalf("err = %v, want ErrUnsupportedContent", err)
	}
	if !strings.Contains(err.Error(), "application/zip") {
		t.Errorf("message should name the type: %v", err)
	}
	if len(docRepo.docs) != 0 || len(jobRepo.jobs) != 0 {
		t.Errorf("queued %d docs / %d jobs, want none", len(docRepo.docs), len(jobRepo.jobs))
	}
	if gets.Load() != 0 {
		t.Error("the probe downloaded the body; HEAD should have been enough")
	}
}

func TestCapture_ProbeFallsBackToRangedGETWhenHEADRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte{0})
	}))
	defer srv.Close()
	svc, docRepo, _, _ := linkTestService(t, srv)
	if _, _, err := svc.QueueCapture(context.Background(), "org", srv.URL+"/clip", "detailed", nil); !IsUnsupportedContent(err) {
		t.Fatalf("err = %v, want ErrUnsupportedContent", err)
	}
	if len(docRepo.docs) != 0 {
		t.Error("queued an unsupported link")
	}
}

func TestCapture_UnreachableProbeStillQueues(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	svc, docRepo, _, _ := linkTestService(t, srv)
	srv.Close() // the server is gone: the probe can't answer
	if _, _, err := svc.QueueCapture(context.Background(), "org", srv.URL+"/later", "detailed", nil); err != nil {
		t.Fatalf("err = %v; an unreachable probe must not block queueing", err)
	}
	if len(docRepo.docs) != 1 {
		t.Error("link was not queued")
	}
}

func TestCapture_UnsupportedTypeDuringProcessingFailsClearly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"a":1}`)
	}))
	defer srv.Close()
	svc, _, _, _ := linkTestService(t, srv)
	u := srv.URL + "/api"
	err := svc.ProcessCapture(context.Background(), &entities.Document{ID: "d", OrgID: "org", SourceURL: &u})
	if !IsUnsupportedContent(err) {
		t.Fatalf("err = %v, want ErrUnsupportedContent", err)
	}
}

func TestNormalizeCaptureURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"HTTPS://Example.COM/Path?b=2&a=1#section", "https://example.com/Path?a=1&b=2"},
		{"https://example.com", "https://example.com/"},
		{"https://example.com:443/x", "https://example.com/x"},
		{"http://example.com:80/x", "http://example.com/x"},
		{"http://example.com:8080/x", "http://example.com:8080/x"},
		{"https://example.com/a?utm_source=x&UTM_Campaign=y&fbclid=1&gclid=2&id=9", "https://example.com/a?id=9"},
		{"https://example.com/a?utm_medium=email", "https://example.com/a"},
		{"  https://example.com/a?  ", "https://example.com/a"},
		{"https://en.wikipedia.org/wiki/Go_(programming_language)", "https://en.wikipedia.org/wiki/Go_(programming_language)"},
	}
	for _, tt := range tests {
		got, err := NormalizeCaptureURL(tt.in)
		if err != nil {
			t.Errorf("%q: %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("NormalizeCaptureURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, bad := range []string{"not a url", "/relative/path", "://x"} {
		if _, err := NormalizeCaptureURL(bad); err == nil {
			t.Errorf("NormalizeCaptureURL(%q) accepted", bad)
		}
	}
}

func TestCapture_DedupesNormalisedVariants(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
	}))
	defer srv.Close()
	svc, docRepo, _, _ := linkTestService(t, srv)
	host := strings.TrimPrefix(srv.URL, "http://")
	a, _, err := svc.QueueCapture(context.Background(), "org", "http://"+host+"/post?utm_source=newsletter#comments", "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := svc.QueueCapture(context.Background(), "org", "HTTP://"+strings.ToUpper(host)+"/post?fbclid=abc", "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID || len(docRepo.docs) != 1 {
		t.Errorf("variants created %d documents, want 1", len(docRepo.docs))
	}
	if *a.SourceURL != "http://"+host+"/post" {
		t.Errorf("stored source URL %q, want the normalised form", *a.SourceURL)
	}
}

func TestCapture_ReportsDuplicate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
	}))
	defer srv.Close()
	svc, _, _, _ := linkTestService(t, srv)
	_, _, first, err := svc.QueueCaptureReportingDuplicate(context.Background(), "org", srv.URL+"/post", "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, again, err := svc.QueueCaptureReportingDuplicate(context.Background(), "org", srv.URL+"/post?utm_source=x", "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if first || !again {
		t.Errorf("duplicate flags = %v then %v, want false then true", first, again)
	}
}

// A capture stored before normalisation (raw URL) is still found.
func TestCapture_DedupeFindsLegacyRawURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	svc, docRepo, _, _ := linkTestService(t, srv)
	raw := srv.URL + "/old#frag"
	docRepo.docs = append(docRepo.docs, &entities.Document{ID: "legacy", OrgID: "org", SourceURL: &raw})
	doc, _, err := svc.QueueCapture(context.Background(), "org", raw, "detailed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc.ID != "legacy" {
		t.Errorf("got %s, want the legacy capture", doc.ID)
	}
}

func TestClassifyLink(t *testing.T) {
	mustURL := func(s string) *url.URL { u, _ := url.Parse(s); return u }
	tests := []struct {
		ct, u string
		kind  linkKind
		mime  string
	}{
		{"text/html; charset=utf-8", "https://x/a", linkHTML, ""},
		{"application/pdf", "https://x/a", linkFile, "application/pdf"},
		{"application/octet-stream", "https://x/report.PDF", linkFile, "application/pdf"},
		{"application/octet-stream", "https://x/blob", linkUnsupported, ""},
		{"", "https://x/page", linkHTML, ""},
		{"audio/mpeg", "https://x/ep", linkAudio, "audio/mpeg"},
		{"image/png", "https://x/i", linkFile, "image/png"},
		{"application/json", "https://x/api", linkUnsupported, ""},
		{"video/mp4", "https://x/v.mp4", linkUnsupported, ""},
	}
	for _, tt := range tests {
		k, m := classifyLink(tt.ct, mustURL(tt.u))
		if k != tt.kind || m != tt.mime {
			t.Errorf("classifyLink(%q, %q) = %v %q, want %v %q", tt.ct, tt.u, k, m, tt.kind, tt.mime)
		}
	}
	_ = errors.New
}
