package infrastructure

import (
	"bytes"
	"errors"
	"fmt"
)

// CredentialCipher is the AES-GCM sealer used for connector credentials at
// rest. Satisfied by *security.Cipher.
type CredentialCipher interface {
	Encrypt(plaintext []byte) ([]byte, error)
	Decrypt(data []byte) ([]byte, error)
}

// sealedCredentialPrefix marks a connector_credentials.encrypted_payload value
// that was sealed by CredentialCipher. Rows written before encryption existed
// hold raw JSON (which can never start with this prefix) and are read as-is,
// then sealed the next time they are saved (e.g. on token refresh).
var sealedCredentialPrefix = []byte("enc:v1:")

// ErrCredentialKeyMissing means a sealed credential was read but no
// CREDENTIAL_ENCRYPTION_KEY is configured to open it.
var ErrCredentialKeyMissing = errors.New("connector credential is encrypted but CREDENTIAL_ENCRYPTION_KEY is not set")

// sealCredential encrypts a credential payload for storage. With no cipher it
// returns the payload unchanged (development without a key).
func sealCredential(c CredentialCipher, plaintext []byte) ([]byte, error) {
	if c == nil {
		return plaintext, nil
	}
	ct, err := c.Encrypt(plaintext)
	if err != nil {
		return nil, fmt.Errorf("seal connector credential: %w", err)
	}
	return append(append([]byte{}, sealedCredentialPrefix...), ct...), nil
}

// openCredential reverses sealCredential. Legacy plaintext rows pass through.
func openCredential(c CredentialCipher, stored []byte) ([]byte, error) {
	if !bytes.HasPrefix(stored, sealedCredentialPrefix) {
		return stored, nil
	}
	if c == nil {
		return nil, ErrCredentialKeyMissing
	}
	pt, err := c.Decrypt(stored[len(sealedCredentialPrefix):])
	if err != nil {
		return nil, fmt.Errorf("open connector credential: %w", err)
	}
	return pt, nil
}
