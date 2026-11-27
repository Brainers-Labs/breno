package mcpgateway

import (
	"net"
	"testing"
)

func FuzzCheckURL(f *testing.F) {
	for _, seed := range []string{
		"https://mcp.example.com/sse",
		"http://localhost:8080/mcp",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.1/",
		"https://user:pass@example.com/",
		"not a url",
		"",
	} {
		f.Add(seed)
	}
	c := NewClient(Options{})
	f.Fuzz(func(t *testing.T, raw string) {
		u, err := c.CheckURL(raw)
		if err != nil {
			return
		}
		if u == nil {
			t.Fatal("nil URL with nil error")
		}
		if u.Scheme != "https" {
			t.Fatalf("accepted non-https scheme %q", u.Scheme)
		}
		if u.User != nil {
			t.Fatal("accepted URL with userinfo")
		}
	})
}

func FuzzBlockedIP(f *testing.F) {
	for _, seed := range [][]byte{
		{127, 0, 0, 1},
		{10, 0, 0, 1},
		{169, 254, 169, 254},
		{8, 8, 8, 8},
		{0, 0, 0, 0},
		net.ParseIP("::1"),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		ip := net.IP(raw)
		_ = blockedIP(ip) // must never panic on arbitrary bytes
	})
}
