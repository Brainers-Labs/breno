package manifest

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
)

func VerifySignature(m *PluginManifest, publicKeyHex string) (bool, error) {
	if m.Signature == "" {
		return false, fmt.Errorf("plugin is unsigned")
	}

	pubBytes, err := hex.DecodeString(publicKeyHex)
	if err != nil {
		return false, fmt.Errorf("invalid public key: %w", err)
	}

	sigBytes, err := hex.DecodeString(m.Signature)
	if err != nil {
		return false, fmt.Errorf("invalid signature encoding: %w", err)
	}

	// Payload data is formed by hashing or joining name+version
	data := []byte(m.Name + "@" + m.Version)

	if !ed25519.Verify(pubBytes, data, sigBytes) {
		return false, fmt.Errorf("signature verification failed")
	}

	return true, nil
}
