package extractor

import (
	"context"
	"errors"
)

// ErrDeferred is returned by an extractor, when the caller asked it to defer
// slow work, instead of doing that work: scanned-page reading (one vision call
// per page) and audio transcription take longer than an upload request may.
// The caller stores the file and extracts it later, in the background.
var ErrDeferred = errors.New("extraction deferred")

type deferKey struct{}

// WithDeferSlow marks ctx so extractors that would need slow work (OCR,
// transcription) return ErrDeferred instead. Fast formats are unaffected.
func WithDeferSlow(ctx context.Context) context.Context {
	return context.WithValue(ctx, deferKey{}, true)
}

func deferSlow(ctx context.Context) bool {
	v, _ := ctx.Value(deferKey{}).(bool)
	return v
}

// IsDeferring reports whether ctx asks extractors to defer slow work.
func IsDeferring(ctx context.Context) bool { return deferSlow(ctx) }
