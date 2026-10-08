package platform

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestValidateRedirectURI(t *testing.T) {
	ok := []string{
		"https://claude.ai/api/mcp/auth_callback",
		"https://claude.com/api/mcp/auth_callback",
		"https://chatgpt.com/connector_platform_oauth_redirect",
		"http://localhost:6274/oauth/callback",
		"http://127.0.0.1:33418/callback",
		"http://[::1]:8080/cb",
	}
	for _, u := range ok {
		if err := ValidateRedirectURI(u); err != nil {
			t.Errorf("%s: expected valid, got %v", u, err)
		}
	}
	bad := []string{
		"",
		"http://evil.example.com/cb",   // plain http off-loopback
		"http://localhost.evil.com/cb", // not loopback
		"https://claude.ai/cb#frag",    // fragment
		"https://user:pw@claude.ai/cb", // credentials
		"javascript:alert(1)",          // script scheme
		"cursor://anysphere/cb",        // custom scheme
		"/relative/path",               // not absolute
		"https:///no-host",             // no host
		"https://x.example/" + strings.Repeat("a", 2100),
	}
	for _, u := range bad {
		if err := ValidateRedirectURI(u); err == nil {
			t.Errorf("%q: expected rejection", u)
		}
	}
}

func TestVerifyPKCE(t *testing.T) {
	verifier := strings.Repeat("v", 43) + "-._~abc"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if !VerifyPKCE(verifier, challenge) {
		t.Fatal("matching verifier rejected")
	}
	if VerifyPKCE(verifier+"x", challenge) {
		t.Fatal("wrong verifier accepted")
	}
	if VerifyPKCE("short", challenge) {
		t.Fatal("too-short verifier accepted")
	}
}

func TestParseOAuthScopes(t *testing.T) {
	got := ParseOAuthScopes("ask openid READ ask bogus")
	if strings.Join(got, " ") != "read ask" {
		t.Fatalf("got %v", got)
	}
	if len(ParseOAuthScopes("")) != 0 {
		t.Fatal("empty scope should parse to nothing")
	}
}

func TestNormalizeResource(t *testing.T) {
	if NormalizeResource("HTTPS://API.Example.com/mcp/") != NormalizeResource("https://api.example.com/mcp") {
		t.Fatal("case / trailing slash should not matter")
	}
	if NormalizeResource("https://api.example.com/other") == NormalizeResource("https://api.example.com/mcp") {
		t.Fatal("different paths must differ")
	}
}

func TestOAuthConfigAndMetadata(t *testing.T) {
	cfg := NewOAuthConfig("https://api.breno.test/api/v1/", "https://app.breno.test/")
	if cfg.Issuer != "https://api.breno.test" || cfg.Resource != "https://api.breno.test/mcp" ||
		cfg.ConsentURL != "https://app.breno.test/oauth/consent" || cfg.ResourcePath() != "/mcp" {
		t.Fatalf("config: %+v", cfg)
	}
	svc := NewOAuthService(nil, cfg)
	if svc.Config().CodeTTL > defaultOAuthCodeTTL {
		t.Fatal("code TTL must be <= 60s")
	}
	prm := svc.ProtectedResourceMetadata()
	if prm["resource"] != cfg.Resource {
		t.Fatalf("resource: %v", prm["resource"])
	}
	if as, _ := prm["authorization_servers"].([]string); len(as) != 1 || as[0] != cfg.Issuer {
		t.Fatalf("authorization_servers: %v", prm["authorization_servers"])
	}
	asm := svc.AuthorizationServerMetadata()
	for k, want := range map[string]string{
		"issuer":                 cfg.Issuer,
		"authorization_endpoint": cfg.Issuer + "/oauth/authorize",
		"token_endpoint":         cfg.Issuer + "/oauth/token",
		"registration_endpoint":  cfg.Issuer + "/oauth/register",
		"revocation_endpoint":    cfg.Issuer + "/oauth/revoke",
	} {
		if asm[k] != want {
			t.Errorf("%s = %v, want %s", k, asm[k], want)
		}
	}
	if m, _ := asm["code_challenge_methods_supported"].([]string); len(m) != 1 || m[0] != "S256" {
		t.Errorf("code_challenge_methods_supported: %v", m)
	}
}
