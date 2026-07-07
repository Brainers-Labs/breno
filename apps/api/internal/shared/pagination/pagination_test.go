package pagination

import (
	"net/http/httptest"
	"testing"
)

func parseFrom(query string) Params {
	r := httptest.NewRequest("GET", "/x?"+query, nil)
	return Parse(r)
}

func TestParse_Defaults(t *testing.T) {
	p := parseFrom("")
	if p.Limit != DefaultLimit || p.Offset != 0 {
		t.Errorf("expected defaults, got %+v", p)
	}
}

func TestParse_ClampsToMax(t *testing.T) {
	if p := parseFrom("limit=99999"); p.Limit != MaxLimit {
		t.Errorf("expected clamp to %d, got %d", MaxLimit, p.Limit)
	}
}

func TestParse_IgnoresInvalid(t *testing.T) {
	if p := parseFrom("limit=abc&offset=-5"); p.Limit != DefaultLimit || p.Offset != 0 {
		t.Errorf("invalid values should fall back to defaults, got %+v", p)
	}
}

func TestNewMeta_HasMore(t *testing.T) {
	p := Params{Limit: 50, Offset: 0}
	if !p.NewMeta(50).HasMore {
		t.Error("a full page should signal has_more")
	}
	if p.NewMeta(10).HasMore {
		t.Error("a partial page should not signal has_more")
	}
}
