package config

import "testing"

func TestMaxAnalysedSectionsFromEnv(t *testing.T) {
	cases := map[string]int{"": 150, "150": 150, "1": 1, "5000": 5000, "5001": 150, "0": 150, "-1": 150, "x": 150, " 300 ": 300}
	for in, want := range cases {
		t.Setenv("AI_MAX_ANALYSED_SECTIONS", in)
		if got := maxAnalysedSectionsFromEnv(); got != want {
			t.Errorf("AI_MAX_ANALYSED_SECTIONS=%q -> %d, want %d", in, got, want)
		}
	}
}

func TestOCRMaxPagesFromEnv(t *testing.T) {
	cases := map[string]int{"": 100, "100": 100, "1": 1, "250": 250, "1000": 1000, "1001": 100, "0": 100, "-5": 100, "abc": 100, " 40 ": 40}
	for in, want := range cases {
		t.Setenv("OCR_MAX_PAGES", in)
		if got := ocrMaxPagesFromEnv(); got != want {
			t.Errorf("OCR_MAX_PAGES=%q -> %d, want %d", in, got, want)
		}
	}
}

func TestChunkConcurrencyFromEnv(t *testing.T) {
	cases := map[string]int{
		"":       4, // unset: the default
		"4":      4,
		"1":      1, // strictly sequential, as before
		"8":      8,
		"16":     16, // the ceiling
		"17":     4,  // above the ceiling: the default, not a startup failure
		"0":      4,
		"-3":     4,
		"abc":    4,
		" 6 ":    6, // stray whitespace from a .env file
		"2.5":    4,
		"999999": 4,
	}
	for in, want := range cases {
		t.Setenv("AI_CHUNK_CONCURRENCY", in)
		if got := chunkConcurrencyFromEnv(); got != want {
			t.Errorf("AI_CHUNK_CONCURRENCY=%q -> %d, want %d", in, got, want)
		}
	}
}
