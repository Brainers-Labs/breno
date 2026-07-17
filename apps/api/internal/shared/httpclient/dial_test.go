package httpclient

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

// Captures run concurrently through one shared client, so the dial path must be
// safe for parallel use. Run with -race: installing the dialer's Control hook
// per-dial instead of once raced here.
func TestSafeDialContextConcurrent(t *testing.T) {
	dial := SafeDialContext(&net.Dialer{Timeout: time.Second})

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			// The connection itself may fail (no egress in CI); the guard's
			// thread-safety is what is under test.
			_, _ = dial(ctx, "tcp", "example.com:80")
		}()
	}
	wg.Wait()
}

// A hostname that resolves to a private address must be refused at connect
// time, not merely at URL-validation time.
func TestSafeDialContextBlocksPrivateTarget(t *testing.T) {
	dial := SafeDialContext(&net.Dialer{Timeout: time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := dial(ctx, "tcp", "127.0.0.1:80"); err == nil {
		t.Fatal("expected loopback dial to be blocked, got nil error")
	}
}

func TestSafeDialContextBlocksNonWebPorts(t *testing.T) {
	dial := SafeDialContext(&net.Dialer{Timeout: time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := dial(ctx, "tcp", "example.com:5432"); err == nil {
		t.Fatal("expected non-web port dial to be blocked, got nil error")
	}
}

func TestIsIPSafeRanges(t *testing.T) {
	tests := []struct {
		ip   string
		safe bool
	}{
		{"8.8.8.8", true},
		{"1.1.1.1", true},
		{"127.0.0.1", false},
		{"10.1.2.3", false},
		{"172.16.0.1", false},
		{"172.31.255.255", false},
		{"172.32.0.1", true}, // just outside RFC 1918
		{"192.168.1.1", false},
		{"169.254.169.254", false}, // cloud metadata
		{"100.64.0.1", false},      // RFC 6598 CGNAT
		{"100.127.255.255", false},
		{"100.128.0.1", true}, // just outside CGNAT
		{"::1", false},
		{"fc00::1", false},
		{"::ffff:10.0.0.1", false}, // IPv4-mapped private
	}

	for _, tc := range tests {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("could not parse %s", tc.ip)
		}
		if got := IsIPSafe(ip); got != tc.safe {
			t.Errorf("IsIPSafe(%s) = %v, want %v", tc.ip, got, tc.safe)
		}
	}
}

// An unparseable address must be refused, not allowed through.
func TestIsIPSafeRejectsNil(t *testing.T) {
	if IsIPSafe(nil) {
		t.Fatal("IsIPSafe(nil) = true, want false (must fail closed)")
	}
}
