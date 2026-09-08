package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GitHubIdentity is the subset of GitHub's user API we need to provision or
// resolve an account.
type GitHubIdentity struct {
	ID    int64
	Login string
	Name  string
	Email string
}

// GitHubAuthenticator exchanges an OAuth authorization code for a GitHub
// identity. Unlike Google, GitHub has no OIDC/id_token flow — only a classic
// OAuth2 code-for-token exchange that requires the client secret and must
// happen server-side, never in the browser.
type GitHubAuthenticator struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
}

// NewGitHubAuthenticator returns a configured authenticator, or an error if
// either credential is missing.
func NewGitHubAuthenticator(clientID, clientSecret string) (*GitHubAuthenticator, error) {
	if clientID == "" || clientSecret == "" {
		return nil, errors.New("github: GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET must both be set to enable GitHub login")
	}
	return &GitHubAuthenticator{
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient:   &http.Client{Timeout: 10 * time.Second},
	}, nil
}

type githubTokenResponse struct {
	AccessToken string `json:"access_token"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

type githubUserResponse struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type githubEmailResponse struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// Exchange trades an authorization code for the caller's GitHub identity:
// code -> access token -> GET /user (id/login/name) -> GET /user/emails
// (primary verified email — GitHub's public profile email is frequently
// null, so this second call is the only reliable source and requires the
// user:email scope).
func (a *GitHubAuthenticator) Exchange(ctx context.Context, code string) (*GitHubIdentity, error) {
	token, err := a.exchangeCodeForToken(ctx, code)
	if err != nil {
		return nil, err
	}

	user, err := a.fetchUser(ctx, token)
	if err != nil {
		return nil, err
	}

	email := user.Email
	if email == "" {
		email, err = a.fetchPrimaryVerifiedEmail(ctx, token)
		if err != nil {
			return nil, err
		}
	}
	if email == "" {
		return nil, errors.New("github: account has no verified email address")
	}

	name := user.Name
	if name == "" {
		name = user.Login
	}

	return &GitHubIdentity{ID: user.ID, Login: user.Login, Name: name, Email: strings.ToLower(email)}, nil
}

func (a *GitHubAuthenticator) exchangeCodeForToken(ctx context.Context, code string) (string, error) {
	form := url.Values{
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
		"code":          {code},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("github: token exchange request failed: %w", err)
	}
	defer resp.Body.Close()

	var tr githubTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("github: could not parse token response: %w", err)
	}
	if tr.Error != "" {
		return "", fmt.Errorf("github: token exchange rejected: %s", tr.ErrorDesc)
	}
	if tr.AccessToken == "" {
		return "", errors.New("github: token exchange returned no access token")
	}
	return tr.AccessToken, nil
}

func (a *GitHubAuthenticator) apiGet(ctx context.Context, path, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "breno-app")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("github: request to %s failed: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("github: %s returned %d: %s", path, resp.StatusCode, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (a *GitHubAuthenticator) fetchUser(ctx context.Context, token string) (*githubUserResponse, error) {
	var user githubUserResponse
	if err := a.apiGet(ctx, "/user", token, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

func (a *GitHubAuthenticator) fetchPrimaryVerifiedEmail(ctx context.Context, token string) (string, error) {
	var emails []githubEmailResponse
	if err := a.apiGet(ctx, "/user/emails", token, &emails); err != nil {
		return "", err
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}
	for _, e := range emails {
		if e.Verified {
			return e.Email, nil
		}
	}
	return "", nil
}
