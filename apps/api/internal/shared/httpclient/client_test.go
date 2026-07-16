package httpclient

import (
	"net/url"
	"testing"
)

func TestIsURLSafe(t *testing.T) {
	tests := []struct {
		urlStr string
		safe   bool
	}{
		{"https://www.google.com", true},
		{"http://wikipedia.org", true},
		{"http://127.0.0.1", false},
		{"http://localhost", false},
		{"http://localhost:8080/api/v1", false},
		{"http://169.254.169.254/latest/meta-data", false},
		{"http://10.0.0.1", false},
		{"http://172.16.5.5", false},
		{"http://192.168.1.100", false},
		{"http://cb-postgres:5432", false}, // non-standard port and private host resolution
		{"ftp://google.com", false},         // unsupported scheme
		{"https://google.com:8443", false},  // non-standard port
	}

	for _, tc := range tests {
		u, err := url.Parse(tc.urlStr)
		if err != nil {
			t.Fatalf("failed to parse url %s: %v", tc.urlStr, err)
		}

		err = IsURLSafe(u)
		isSafe := err == nil
		if isSafe != tc.safe {
			t.Errorf("expected safety for %s to be %v, got %v (err: %v)", tc.urlStr, tc.safe, isSafe, err)
		}
	}
}
