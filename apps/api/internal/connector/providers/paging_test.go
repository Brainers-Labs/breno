package providers

import "testing"

func TestPagedCursorRoundTrip(t *testing.T) {
	c := parsePaged("2026-01-01T00:00:00Z")
	if c.Since != "2026-01-01T00:00:00Z" || c.Page != "" {
		t.Fatalf("plain checkpoint %+v", c)
	}
	cp, more := c.next("offset-2", "2026-02-01T00:00:00Z")
	if !more {
		t.Fatal("a next page means more")
	}
	r := parsePaged(cp)
	if r.Since != c.Since || r.Page != "offset-2" || r.Newest != "2026-02-01T00:00:00Z" || r.newestOf() != "2026-02-01T00:00:00Z" {
		t.Fatalf("resumed %+v", r)
	}
	final, more := r.next("", r.newestOf())
	if more || final != "2026-02-01T00:00:00Z" {
		t.Fatalf("final %q %v", final, more)
	}
	if parsePaged("pc1:{garbage").Since != "" {
		t.Fatal("a corrupt cursor restarts the listing")
	}
}
