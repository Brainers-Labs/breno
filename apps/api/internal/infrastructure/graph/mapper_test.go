package graph

import (
	"testing"
	"time"
)

func TestParseTime(t *testing.T) {
	mapper := NewMapper()

	// Test nil
	if !mapper.parseTime(nil).IsZero() {
		t.Error("expected zero time for nil")
	}

	// Test time.Time
	now := time.Now()
	if mapper.parseTime(now) != now {
		t.Error("expected time.Time to map directly")
	}

	// Test RFC3339 string
	str := "2026-07-03T10:01:49Z"
	parsed := mapper.parseTime(str)
	if parsed.Year() != 2026 || parsed.Month() != 7 || parsed.Day() != 3 {
		t.Errorf("parseTime returned incorrect date: %v", parsed)
	}
}
