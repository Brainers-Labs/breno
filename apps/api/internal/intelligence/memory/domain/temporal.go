package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrStaleVersion: the version being superseded changed underneath (someone
// else superseded it first).
var ErrStaleVersion = errors.New("memory changed since it was read")

// ErrNotFound: the record isn't in this workspace (or isn't visible).
var ErrNotFound = errors.New("not found")

// ErrInvalidValidity: a fact can't become true before the version it replaces.
var ErrInvalidValidity = errors.New("valid_from is before the current version's")

// TemporalRepository is the versioned side of memory (docs 06 §7, 07 §3):
// facts are superseded, never silently overwritten, and can be read as they
// stood at any time. Every method applies the same visibility as reads.
type TemporalRepository interface {
	// SupersedeRecord makes next the current version of old's fact: old keeps
	// its content, moves to key "<key>@<id>", becomes Superseded and valid
	// until next.ValidFrom; next takes the key and links back to old.
	SupersedeRecord(ctx context.Context, old, next *MemoryRecord) error
	// ListVersions returns every version of a fact, oldest first.
	ListVersions(ctx context.Context, orgID uuid.UUID, layer MemoryLayer, key string) ([]*MemoryRecord, error)
	// ListValidAt returns durable facts that were true at t (including ones
	// superseded since).
	ListValidAt(ctx context.Context, orgID uuid.UUID, t time.Time, limit int) ([]*MemoryRecord, error)
	// ListChangedSince returns durable facts that started or stopped being
	// true at or after since, newest first.
	ListChangedSince(ctx context.Context, orgID uuid.UUID, since time.Time, limit int) ([]*MemoryRecord, error)
}

// BaseKey strips the "@<id>" suffix superseded versions carry.
func BaseKey(key string) string {
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '@' {
			if _, err := uuid.Parse(key[i+1:]); err == nil {
				return key[:i]
			}
			break
		}
	}
	return key
}
