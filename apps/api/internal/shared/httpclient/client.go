package httpclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"
)

// maxRedirects matches Go's own default.
//
// It is deliberately not lower: podcast audio is routinely served behind
// analytics prefixes (podtrac → pdst.fm → pscrb.fm → the CDN), and a real
// episode measured at exactly five hops — a cap of five rejected it. Each hop
// is still validated against the SSRF rules, so the depth buys reach without
// widening what we will connect to.
const maxRedirects = 10

// SSRFSafeClient returns an http.Client configured to prevent Server-Side Request Forgery.
func SSRFSafeClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           SafeDialContext(dialer),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	client := &http.Client{
		Timeout:   timeout,
		Transport: &uaTransport{base: transport},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			// Every hop is re-validated, so depth costs reach, not safety.
			return IsURLSafe(req.URL)
		},
	}

	return client
}

// IsURLSafe validates that the URL is safe from SSRF.
func IsURLSafe(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}

	port := u.Port()
	if port != "" && port != "80" && port != "443" {
		return fmt.Errorf("blocked port: %s (only 80/443 allowed)", port)
	}

	host := u.Hostname()
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("failed resolving host %s: %w", host, err)
	}

	if len(ips) == 0 {
		return fmt.Errorf("no IP addresses resolved for host %s", host)
	}

	for _, ip := range ips {
		if !IsIPSafe(ip) {
			return fmt.Errorf("blocked IP address: %s", ip.String())
		}
	}

	return nil
}

// IsIPSafe checks if the IP address is public and safe.
func IsIPSafe(ip net.IP) bool {
	if ip == nil {
		return false
	}

	// Rejects loopback, link-local, multicast, unspec
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return false
	}

	// Rejects RFC 1918 Private Ranges (IPv4)
	if ip4 := ip.To4(); ip4 != nil {
		// 10.0.0.0/8
		if ip4[0] == 10 {
			return false
		}
		// 172.16.0.0/12
		if ip4[0] == 172 && (ip4[1] >= 16 && ip4[1] <= 31) {
			return false
		}
		// 192.168.0.0/16
		if ip4[0] == 192 && ip4[1] == 168 {
			return false
		}
		// 100.64.0.0/10 — RFC 6598 carrier-grade NAT, also used by overlay
		// networks (Tailscale et al.) to address internal hosts.
		if ip4[0] == 100 && (ip4[1] >= 64 && ip4[1] <= 127) {
			return false
		}
		return true
	}

	// Rejects RFC 4193 Unique Local (IPv6)
	if len(ip) == 16 {
		// fc00::/7
		if (ip[0] & 0xfe) == 0xfc {
			return false
		}
	}

	return true
}

// SafeDialContext returns a dial function that intercepts connections and rejects unsafe target IPs.
//
// Control is the authoritative check: it runs after resolution with the concrete
// address the socket is about to reach, so a name that re-resolves to a private
// IP between validation and connect (DNS rebinding) is still refused. It is
// installed once here rather than per-dial because the dialer is shared by every
// concurrent capture.
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, address string) (net.Conn, error) {
	dialer.Control = func(network, address string, c syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil || !IsIPSafe(ip) {
			return fmt.Errorf("connection blocked: IP %s is unsafe", host)
		}
		return nil
	}

	return func(ctx context.Context, network, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}

		if port != "80" && port != "443" {
			return nil, fmt.Errorf("dial blocked: port %s is not allowed", port)
		}

		return dialer.DialContext(ctx, network, address)
	}
}

// DefaultUserAgent identifies sirmX capture fetches. Many sites (Wikimedia
// especially) reject requests with a blank User-Agent, so every outbound
// capture request carries one.
const DefaultUserAgent = "sirmX-capture/1.0 (+https://sirmx.ai; knowledge capture bot)"

type uaTransport struct{ base http.RoundTripper }

func (t *uaTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", DefaultUserAgent)
	}
	return t.base.RoundTrip(req)
}
