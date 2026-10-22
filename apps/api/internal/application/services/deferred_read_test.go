package services

import (
	"context"
	"errors"
	"testing"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/infrastructure/extractor"
)

type fakeStored struct {
	err   error
	calls int
}

func (f *fakeStored) ExtractStored(context.Context, *entities.Document) error {
	f.calls++
	return f.err
}

func TestReadDeferredUpload(t *testing.T) {
	url := "https://example.com/a"
	empty := ""
	cases := []struct {
		name          string
		doc           *entities.Document
		err           error
		wantCalls     int
		wantErr       bool
		wantPermanent bool
	}{
		{"an uploaded file is read", &entities.Document{ID: "d"}, nil, 1, false, false},
		{"empty source url counts as an upload", &entities.Document{ID: "d", SourceURL: &empty}, nil, 1, false, false},
		{"a captured link is left to the capture stage", &entities.Document{ID: "d", SourceURL: &url}, nil, 0, false, false},
		{"a server that cannot read scans fails for good", &entities.Document{ID: "d"}, extractor.ErrOCRUnavailable, 1, true, true},
		{"a server that cannot transcribe fails for good", &entities.Document{ID: "d"}, extractor.ErrTranscriptionUnavailable, 1, true, true},
		{"a provider outage is retried", &entities.Document{ID: "d"}, errors.New("503 from the vision provider"), 1, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeStored{err: c.err}
			svc := &AIPipelineService{}
			svc.SetStoredExtractor(f)
			err := svc.readDeferredUpload(context.Background(), c.doc)
			if (err != nil) != c.wantErr || f.calls != c.wantCalls {
				t.Fatalf("err=%v calls=%d, want err=%v calls=%d", err, f.calls, c.wantErr, c.wantCalls)
			}
			if err != nil && IsPermanent(err) != c.wantPermanent {
				t.Errorf("IsPermanent = %v, want %v (%v)", IsPermanent(err), c.wantPermanent, err)
			}
		})
	}
}

func TestReadDeferredUploadWithoutAnExtractorIsANoOp(t *testing.T) {
	if err := (&AIPipelineService{}).readDeferredUpload(context.Background(), &entities.Document{ID: "d"}); err != nil {
		t.Fatal(err)
	}
}
