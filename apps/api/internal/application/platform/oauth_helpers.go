package platform

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

func supportedOAuthScopes() []string { return append([]string(nil), ValidMCPScopes...) }

// ProtectedResourceMetadata is the RFC 9728 document for the MCP endpoint.
func (s *OAuthService) ProtectedResourceMetadata() map[string]any {
	return map[string]any{
		"resource":                 s.cfg.Resource,
		"authorization_servers":    []string{s.cfg.Issuer},
		"scopes_supported":         supportedOAuthScopes(),
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Breno",
	}
}

// AuthorizationServerMetadata is the RFC 8414 document.
func (s *OAuthService) AuthorizationServerMetadata() map[string]any {
	return map[string]any{
		"issuer":                                         s.cfg.Issuer,
		"authorization_endpoint":                         s.cfg.Issuer + "/oauth/authorize",
		"token_endpoint":                                 s.cfg.Issuer + "/oauth/token",
		"registration_endpoint":                          s.cfg.Issuer + "/oauth/register",
		"revocation_endpoint":                            s.cfg.Issuer + "/oauth/revoke",
		"code_challenge_methods_supported":               []string{"S256"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
		"revocation_endpoint_auth_methods_supported":     []string{"none", "client_secret_post", "client_secret_basic"},
		"scopes_supported":                               supportedOAuthScopes(),
		"authorization_response_iss_parameter_supported": true,
	}
}

/* ------------------------------------------------------------ helpers */

func randomToken(prefix string, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(buf), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func hashEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// NormalizeResource canonicalizes an RFC 8707 resource indicator for
// comparison: lowercase scheme and host, no trailing slash, no fragment.
func NormalizeResource(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func (s *OAuthService) resourceMatches(raw string) bool {
	return raw != "" && NormalizeResource(raw) == NormalizeResource(s.cfg.Resource)
}

// ParseOAuthScopes splits a space-separated scope string, keeps only the
// scopes Breno supports (deduplicated, in canonical order) and reports
// whether anything was requested at all.
func ParseOAuthScopes(scope string) []string {
	want := map[string]bool{}
	for _, sc := range strings.Fields(scope) {
		want[strings.ToLower(sc)] = true
	}
	out := make([]string, 0, len(want))
	for _, v := range ValidMCPScopes {
		if want[v] {
			out = append(out, v)
		}
	}
	return out
}

func subsetOf(sub, of []string) bool {
	set := map[string]bool{}
	for _, v := range of {
		set[v] = true
	}
	for _, v := range sub {
		if !set[v] {
			return false
		}
	}
	return true
}

var pkceRe = regexp.MustCompile(`^[A-Za-z0-9\-._~]{43,128}$`)

// VerifyPKCE checks an S256 code_verifier against its challenge.
func VerifyPKCE(verifier, challenge string) bool {
	if !pkceRe.MatchString(verifier) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return hashEqual(base64.RawURLEncoding.EncodeToString(sum[:]), challenge)
}

// ValidateRedirectURI enforces the registration policy: https anywhere
// (claude.ai, chatgpt.com, Ã¢â‚¬Â¦), or http only on a loopback host for native and
// desktop clients. No fragments, no userinfo.
func ValidateRedirectURI(raw string) error {
	if raw == "" || len(raw) > 2000 {
		return errors.New("redirect URI is empty or too long")
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Opaque != "" {
		return errors.New("redirect URI must be an absolute URL")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("redirect URI must not contain a fragment")
	}
	if u.User != nil {
		return errors.New("redirect URI must not contain credentials")
	}
	host := strings.ToLower(u.Hostname())
	switch strings.ToLower(u.Scheme) {
	case "https":
		if host == "" {
			return errors.New("redirect URI needs a host")
		}
		return nil
	case "http":
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		return errors.New("http redirect URIs are only allowed on localhost / 127.0.0.1")
	default:
		return errors.New("redirect URIs must use https (or http on localhost)")
	}
}

func cleanClientName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	if name == "" {
		name = "MCP client"
	}
	return name
}

func redirectWith(base string, params map[string]string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

/* ------------------------------------------------------ registration */

// ClientRegistrationRequest is the RFC 7591 request body (fields Breno uses).
