package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
)

// Cipher provides authenticated symmetric encryption (AES-256-GCM) for secrets
// at rest — LLM provider API keys and connector credentials. The 32-byte key is
// derived by SHA-256 of CREDENTIAL_ENCRYPTION_KEY, so any key length/encoding
// works. Ciphertext is nonce||sealed, self-describing for Decrypt.
type Cipher struct {
	gcm cipher.AEAD
}

// ErrNoEncryptionKey is returned by NewCipherFromEnv when the env key is unset.
var ErrNoEncryptionKey = errors.New("CREDENTIAL_ENCRYPTION_KEY is not set")

// NewCipher builds a Cipher from a raw key of any length (hashed to 32 bytes).
func NewCipher(rawKey string) (*Cipher, error) {
	if rawKey == "" {
		return nil, ErrNoEncryptionKey
	}
	sum := sha256.Sum256([]byte(rawKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{gcm: gcm}, nil
}

// NewCipherFromEnv builds a Cipher from CREDENTIAL_ENCRYPTION_KEY.
func NewCipherFromEnv() (*Cipher, error) {
	return NewCipher(os.Getenv("CREDENTIAL_ENCRYPTION_KEY"))
}

// Encrypt seals plaintext, returning nonce||ciphertext.
func (c *Cipher) Encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, c.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return c.gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// EncryptString is a convenience wrapper over Encrypt.
func (c *Cipher) EncryptString(s string) ([]byte, error) { return c.Encrypt([]byte(s)) }

// Decrypt opens data produced by Encrypt (nonce||ciphertext).
func (c *Cipher) Decrypt(data []byte) ([]byte, error) {
	ns := c.gcm.NonceSize()
	if len(data) < ns {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ct := data[:ns], data[ns:]
	return c.gcm.Open(nil, nonce, ct, nil)
}

// DecryptString is a convenience wrapper over Decrypt.
func (c *Cipher) DecryptString(data []byte) (string, error) {
	out, err := c.Decrypt(data)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
