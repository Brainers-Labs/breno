package auth

import (
	"time"
)

// OAuthCredential is what the browser sign-in leaves behind: an MCP-scoped
// personal access token (sirmx_mcp_*) plus its refresh token. It is stored
// as one JSON blob under the profile's keyring entry, falling back to the
// same encrypted file mechanism the session token uses.
type OAuthCredential struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	ClientID     string    `json:"client_id,omitempty"`
	IssuedAt     time.Time `json:"issued_at,omitempty"`
}

// SaveOAuthToken persists the credential for a profile.
func (s *Store) SaveOAuthToken(profile string, cred OAuthCredential) error {
	return s.SaveToken(profile+":oauth", marshalCredential(cred))
}

// GetOAuthToken reads the stored credential, or an error if there is none.
func (s *Store) GetOAuthToken(profile string) (OAuthCredential, error) {
	raw, err := s.GetToken(profile + ":oauth")
	if err != nil {
		return OAuthCredential{}, err
	}
	return unmarshalCredential(raw)
}

// DeleteOAuthToken removes the stored credential (and its leftovers).
func (s *Store) DeleteOAuthToken(profile string) error {
	return s.DeleteToken(profile + ":oauth")
}
