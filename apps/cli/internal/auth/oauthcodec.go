package auth

import (
	"encoding/json"
	"fmt"
)

// marshalCredential / unmarshalCredential keep the JSON encoding in one
// place so both the keyring and the encrypted-file fallback hold the same
// shape.

func marshalCredential(cred OAuthCredential) string {
	b, err := json.Marshal(cred)
	if err != nil { // never happens for this struct, but be honest anyway
		return ""
	}
	return string(b)
}

func unmarshalCredential(raw string) (OAuthCredential, error) {
	var cred OAuthCredential
	if err := json.Unmarshal([]byte(raw), &cred); err != nil {
		return OAuthCredential{}, fmt.Errorf("stored sign-in credential is unreadable; sign in again with 'breno login': %v", err)
	}
	if cred.AccessToken == "" {
		return OAuthCredential{}, fmt.Errorf("stored sign-in credential is empty; sign in again with 'breno login'")
	}
	return cred, nil
}
