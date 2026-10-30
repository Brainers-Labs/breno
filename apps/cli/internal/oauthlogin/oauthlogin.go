// Package oauthlogin implements the CLI's real sign-in: OAuth 2.1 with
// PKCE (RFC 8252 loopback redirect) against Breno's own authorization
// server. The browser opens, the user consents in the web app, and the
// CLI receives an MCP-scoped personal access token (sirmx_mcp_*) plus a
// refresh token. Nothing is sent unencrypted outside loopback.
package oauthlogin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Endpoints comes from RFC 8414 server metadata.
type Endpoints struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RegistrationEndpoint  string `json:"registration_endpoint"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
	Resource              string `json:"resource,omitempty"`
}

// Discover fetches the authorization-server metadata from the API origin
// (which may include /api/v1; the OAuth server lives at the issuer root).
func Discover(ctx context.Context, httpClient *http.Client, apiBase string) (*Endpoints, error) {
	issuer := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(apiBase), "/"), "/api/v1")
	if issuer == "" {
		return nil, fmt.Errorf("the profile's api_url must point at your Breno API")
	}
	return fetchMetadata(ctx, httpClient, issuer+"/.well-known/oauth-authorization-server")
}

func fetchMetadata(ctx context.Context, httpClient *http.Client, u string) (*Endpoints, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Breno's OAuth metadata at %s: %v", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("OAuth metadata at %s returned %d: %s", u, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var eps Endpoints
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&eps); err != nil {
		return nil, fmt.Errorf("OAuth metadata at %s is not decodable: %v", u, err)
	}
	if eps.AuthorizationEndpoint == "" || eps.TokenEndpoint == "" {
		return nil, fmt.Errorf("OAuth metadata at %s lacks authorization/token endpoints", u)
	}
	return &eps, nil
}

/* --------------------------------------------------------------- PKCE */

// PKCE is a one-run verifier/challenge pair (RFC 7636, S256).
type PKCE struct {
	Verifier  string
	Challenge string
	Method    string
}

func NewPKCE() (*PKCE, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	return &PKCE{
		Verifier:  verifier,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
		Method:    "S256",
	}, nil
}

/* ----------------------------------------------------------- client */

// registrationRequest is the RFC 7591 document the CLI posts.
type registrationRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
}

type clientRegistration struct {
	ClientID string `json:"client_id"`
}

// RegisterClient performs dynamic client registration for a public
// (token_endpoint_auth_method "none") native client at the given port.
func RegisterClient(ctx context.Context, httpClient *http.Client, registrationEndpoint string, redirectURIs []string, scopes string) (string, error) {
	for _, ru := range redirectURIs {
		if !isLoopbackRedirect(ru) {
			return "", fmt.Errorf("refusing to register a non-loopback redirect_uri over the wire: %s", ru)
		}
	}
	body, err := json.Marshal(registrationRequest{
		ClientName:              "Breno CLI",
		RedirectURIs:            redirectURIs,
		TokenEndpointAuthMethod: "none",
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		Scope:                   scopes,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, registrationEndpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("dynamic client registration failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("dynamic client registration returned %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var cr clientRegistration
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil || cr.ClientID == "" {
		return "", fmt.Errorf("dynamic client registration returned no client_id")
	}
	return cr.ClientID, nil
}

func isLoopbackRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Fragment != "" {
		// Loopback only, and fragments are refused exactly like the
		// server's own ValidateRedirectURI does.
		return false
	}
	host := u.Hostname()
	return host == "127.0.0.1" || host == "localhost" || strings.EqualFold(host, "::1")
}

/* ------------------------------------------------------- callback */

// callbackResult carries what the browser handed back.
type callbackResult struct {
	Code             string
	State            string
	Error            string
	ErrorDescription string
}

type loopbackServer struct {
	srv *http.Server
}

// serveLoopback serves the page the browser lands on and reports exactly
// one result (code or error) on the channel, then the caller shuts it down.
func serveLoopback(ln net.Listener, path string) (*loopbackServer, <-chan *callbackResult, <-chan error) {
	mux := http.NewServeMux()
	done := make(chan *callbackResult, 1)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	srvErr := make(chan error, 1)

	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		res := &callbackResult{
			Code:             q.Get("code"),
			State:            q.Get("state"),
			Error:            q.Get("error"),
			ErrorDescription: q.Get("error_description"),
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if res.Error != "" {
			_, _ = w.Write([]byte(loopbackPage("Sign-in was not completed", html.EscapeString(res.ErrorDescription))))
		} else {
			_, _ = w.Write([]byte(loopbackPage("You are signed in", "You can close this tab and go back to the terminal.")))
		}
		select {
		case done <- res:
		default:
		}
	})
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			select {
			case srvErr <- err:
			default:
			}
		}
	}()
	return &loopbackServer{srv: srv}, done, srvErr
}

func (l *loopbackServer) Close() {
	_ = l.srv.Close()
}

func loopbackPage(title, body string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>` + title + `</title></head>` +
		`<body style="font-family:system-ui,sans-serif;max-width:32rem;margin:20vh auto 0;padding:0 1rem">` +
		`<h2 style="margin-bottom:0.4rem">` + title + `</h2><p>` + body + `</p></body></html>`
}

func awaitCallback(done <-chan *callbackResult, srvErr <-chan error, timeout time.Duration) (*callbackResult, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-done:
		return res, nil
	case err := <-srvErr:
		return nil, fmt.Errorf("the local redirect listener failed: %v", err)
	case <-timer.C:
		return nil, fmt.Errorf("timed out waiting for the browser to return (no sign-in completed)")
	}
}

/* --------------------------------------------------------- browser */

// OpenBrowser opens url in the user's default browser. It reports
// failure honestly — when opening fails, the caller prints the URL so
// the user can open it manually.
func OpenBrowser(rawurl string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawurl)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawurl)
	default:
		cmd = exec.Command("xdg-open", rawurl)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not open a browser automatically (open %s manually)", rawurl)
	}
	return cmd.Process.Release()
}

// openBrowserHook exists so tests can simulate the browser hop without
// launching a real browser. Production code always goes through the real
// OpenBrowser above.
var openBrowserHook = OpenBrowser

/* ------------------------------------------------------ token calls */

// TokenSet is what an exchange/refresh returns.
type TokenSet struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	ClientID     string `json:"-"`
}

// Run executes the whole flow: discover metadata, bind the loopback
// port, register the public client with that exact redirect URI, open
// the browser, receive the redirect, and exchange the code. Every step
// reports real failures — nothing is locally simulated.
func Run(ctx context.Context, httpClient *http.Client, apiBase string, scopes string, timeout time.Duration, state string, prompt func(format string, args ...interface{})) (*TokenSet, error) {
	if prompt == nil {
		prompt = func(string, ...interface{}) {}
	}
	eps, err := Discover(ctx, httpClient, apiBase)
	if err != nil {
		return nil, err
	}
	if eps.RegistrationEndpoint == "" {
		return nil, fmt.Errorf("this deployment's OAuth metadata has no registration endpoint")
	}
	pkce, err := NewPKCE()
	if err != nil {
		return nil, err
	}

	// Bind first, then register the redirect URI with the real port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("no free loopback port: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", port)

	clientID, err := RegisterClient(ctx, httpClient, eps.RegistrationEndpoint, []string{redirect}, scopes)
	if err != nil {
		return nil, err
	}

	// The listener must accept before the browser is opened.
	srv, done, srvErr := serveLoopback(ln, "/callback")
	defer srv.Close()

	authorize := buildAuthorizeURL(eps.AuthorizationEndpoint, clientID, redirect, state, pkce.Challenge, scopes, eps.Resource)
	prompt("A browser window will open to sign in and approve the CLI.\nIf it does not open, paste this URL yourself:\n%s\n", authorize)
	if err := openBrowserHook(authorize); err != nil {
		prompt("%s\n", err)
	}

	var ctxDone <-chan struct{}
	if ctx != nil {
		ctxDone = ctx.Done()
	}
	var res *callbackResult
	select {
	case r := <-done:
		res = r
	case err := <-srvErr:
		return nil, fmt.Errorf("the local redirect listener failed: %v", err)
	case <-ctxDone:
		return nil, fmt.Errorf("sign-in cancelled")
	case <-time.After(timeout):
		return nil, fmt.Errorf("timed out waiting for the browser to return (no sign-in completed)")
	}

	if res.Error != "" {
		return nil, fmt.Errorf("the sign-in was refused: %s (%s)", res.Error, res.ErrorDescription)
	}
	if res.Code == "" {
		return nil, fmt.Errorf("the sign-in redirect carried no authorization code")
	}
	if res.State != state {
		return nil, fmt.Errorf("the redirect's state did not match (possible interference); nothing was stored")
	}

	ts, err := exchangeCode(ctx, httpClient, eps.TokenEndpoint, clientID, res.Code, redirect, pkce.Verifier, eps.Resource)
	if ts == nil {
		return nil, err
	}
	ts.ClientID = clientID
	return ts, nil
}

func buildAuthorizeURL(endpoint, clientID, redirect, state, challenge, scopes, resource string) string {
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirect)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if scopes != "" {
		q.Set("scope", scopes)
	}
	if resource != "" {
		q.Set("resource", resource)
	}
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	return endpoint + sep + q.Encode()
}

func postForm(ctx context.Context, httpClient *http.Client, endpoint string, form url.Values) (*TokenSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		var oe struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		if json.Unmarshal(raw, &oe) == nil && oe.Error != "" {
			return nil, fmt.Errorf("token endpoint refused (%s): %s", oe.Error, oe.ErrorDescription)
		}
		return nil, fmt.Errorf("token endpoint returned %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var ts TokenSet
	if err := json.Unmarshal(raw, &ts); err != nil {
		return nil, fmt.Errorf("token endpoint body is not decodable: %v", err)
	}
	if ts.AccessToken == "" {
		return nil, fmt.Errorf("token endpoint returned no access_token")
	}
	if ts.TokenType != "" && !strings.EqualFold(ts.TokenType, "bearer") {
		return nil, fmt.Errorf("token endpoint returned an unsupported token type %q", ts.TokenType)
	}
	return &ts, nil
}

func exchangeCode(ctx context.Context, httpClient *http.Client, tokenEndpoint, clientID, code, redirect, verifier, resource string) (*TokenSet, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", clientID)
	form.Set("code", code)
	form.Set("redirect_uri", redirect)
	form.Set("code_verifier", verifier)
	if resource != "" {
		form.Set("resource", resource)
	}
	return postForm(ctx, httpClient, tokenEndpoint, form)
}

// Refresh exchanges a refresh token for a fresh TokenSet.
func Refresh(ctx context.Context, httpClient *http.Client, tokenEndpoint, clientID, refreshToken, resource string) (*TokenSet, error) {
	if refreshToken == "" {
		return nil, fmt.Errorf("no refresh token stored; sign in again with 'breno login'")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", clientID)
	form.Set("refresh_token", refreshToken)
	if resource != "" {
		form.Set("resource", resource)
	}
	return postForm(ctx, httpClient, tokenEndpoint, form)
}
