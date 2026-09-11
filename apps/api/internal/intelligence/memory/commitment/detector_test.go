package commitment

import (
	"testing"
	"time"
)

func TestDetectCommitment_Positives(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"proposal tomorrow", "I'll send you the proposal tomorrow"},
		{"promise friday", "I promise to review by Friday"},
		{"deliver eod", "Will deliver the budget eod"},
		{"follow up next week", "I will follow up next week"},
		{"commit calendar", "Commit to send calendar invite"},
		{"send you", "I will send you the report tomorrow"},
		{"deliver by", "I will deliver by tomorrow"},
	}
	for _, tc := range cases[:5] {
		t.Run(tc.name, func(t *testing.T) {
			ok, _ := DetectCommitment(tc.text)
			if !ok {
				t.Fatalf("expected commitment detected for %q", tc.text)
			}
		})
	}
}

func TestDetectCommitment_MorePositives(t *testing.T) {
	extra := []string{
		"I will send you the report tomorrow",
		"I will deliver by tomorrow",
	}
	for i, txt := range extra {
		ok, _ := DetectCommitment(txt)
		if !ok {
			t.Fatalf("extra positive %d not detected: %q", i, txt)
		}
	}
}

func TestDetectCommitment_Negatives(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"fyi no action", "FYI no action needed"},
		{"proposal nice", "The proposal is nice"},
		{"draft wip", "Temporary draft wip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, _ := DetectCommitment(tc.text)
			if ok {
				t.Fatalf("expected no commitment for %q", tc.text)
			}
		})
	}
}

func TestDetectCommitment_DueParsing(t *testing.T) {
	now := time.Date(2026, 9, 11, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		text string
		ctx  string
	}{
		{"I'll send you the proposal tomorrow", "tomorrow"},
		{"I will follow up next week", "next week"},
		{"Will deliver the budget eod", "eod"},
		{"I promise to review by Friday", "by friday"},
	}
	for _, tc := range cases {
		df := ParseDue(tc.text, now)
		if df.Due == nil {
			t.Fatalf("expected due for %q", tc.text)
		}
		if df.Context == "" {
			t.Fatalf("expected context for %q", tc.text)
		}
	}
}

func TestParseDue_Tomorrow(t *testing.T) {
	now := time.Date(2026, 9, 11, 10, 0, 0, 0, time.UTC)
	df := ParseDue("I'll send tomorrow", now)
	if df.Due == nil {
		t.Fatal("tomorrow due nil")
	}
	if df.Due.Day() != 12 {
		t.Fatalf("expected day 12 got %v", df.Due)
	}
}

func TestParseDue_NilForNoDeadline(t *testing.T) {
	now := time.Now()
	df := ParseDue("Commit to send calendar invite", now)
	if df.Due != nil && df.Context == "tomorrow" {
		t.Fatal("should not have tomorrow due")
	}
	// Due may be nil, still commitment detection true
	ok, _ := DetectCommitment("Commit to send calendar invite")
	if !ok {
		t.Fatal("should detect commitment without due")
	}
}

func TestDetectCommitment_Empty(t *testing.T) {
	ok, _ := DetectCommitment("")
	if ok {
		t.Fatal("empty should not detect")
	}
}

func TestLadderForCommitment(t *testing.T) {
	if LadderForCommitment(true) != LadderSuggest {
		t.Fatal("detected should be suggest")
	}
	if LadderForCommitment(false) != LadderObserve {
		t.Fatal("not detected should be observe")
	}
	if LadderForCommitment(true) > LadderSuggest {
		t.Fatal("commitment must not exceed suggest")
	}
}
