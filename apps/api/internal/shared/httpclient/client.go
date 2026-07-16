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
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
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
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, address string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}

		if port != "80" && port != "443" {
			return nil, fmt.Errorf("dial blocked: port %s is not allowed", port)
		}

		ips, err := net.LookupIP(host)
		if err != nil {
			return nil, err
		}

		for _, ip := range ips {
			if !IsIPSafe(ip) {
				return nil, fmt.Errorf("dial blocked: target IP %s is unsafe", ip.String())
			}
		}

		// Configure control hook on the connection to prevent TOCTOU redirect races
		dialer.Control = func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip != nil && !IsIPSafe(ip) {
				return fmt.Errorf("connection blocked: IP %s is unsafe", ip.String())
			}
			return nil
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
