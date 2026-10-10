package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Cipher provides authenticated symmetric encryption (AES-256-GCM) for secrets
// at rest — LLM provider API keys and connector credentials. Each key is
// 32 bytes derived by SHA-256 of its configured string, so any length or
// encoding works.
//
// It holds a *keyring*, not one key: a version that every new write is sealed
// with, and the older versions kept only so existing rows can still be opened.
// That is what makes rotation possible at all. A single-key cipher has no way
// to change keys — re-keying it makes every stored credential unreadable, so in
// practice the key never changes, and a key that cannot be rotated is a key
// that stays in the secret manifest, the CI logs and the laptop that generated
// it for the life of the product.
//
// Wire format, oldest first:
//
//	v1 (legacy)  nonce || sealed                       — no marker; sha256(key v1)
//	v2           "kb2:" || version:1 || nonce || sealed
//
// The version byte is what lets a rotation be gradual: every row written after
// a new key lands is v2, every row written before it stays readable, and
// cmd/reseal walks the tables at leisure to bring the old ones forward. A blob
// with no marker is v1 and opens with the version-1 key, which is exactly how
// the pre-rotation ciphertext was written.
type Cipher struct {
	current  cipher.AEAD
	version  uint8
	byVer    map[uint8]cipher.AEAD
	versions []uint8 // sorted, for error messages and for reseal ordering
}

// ErrNoEncryptionKey is returned by NewCipherFromEnv when no key is configured.
var ErrNoEncryptionKey = errors.New("CREDENTIAL_ENCRYPTION_KEY is not set")

// keyMagic marks a versioned blob. Four ASCII bytes, so a v1 blob (which begins
// with a random nonce) can collide with it only at probability 2^-32 — and a
// collision fails closed, as a decrypt error, rather than silently.
var keyMagic = []byte("kb2:")

// LegacyKeyVersion is the version a key configured the old way carries, and the
// version an unmarked blob is assumed to have been sealed with.
const LegacyKeyVersion uint8 = 1

// ErrUnknownKeyVersion means a blob is marked with a key version this process
// does not hold — the operator rotated a key away before everything was
// re-sealed.
var ErrUnknownKeyVersion = errors.New("ciphertext was sealed with a key version that is not configured")

// KeyEntry is one key in the ring: the version it seals under, and the key
// material itself.
type KeyEntry struct {
	Version uint8
	Key     string
}

// NewCipher builds a Cipher from a single raw key of any length. It is the
// version-1 key, which is what the pre-rotation configuration was.
//
// An empty key is ErrNoEncryptionKey rather than the ring's per-version error:
// "no key is configured" and "the key at version 3 is empty" are different
// things to an operator, and this is the single-key path where there is only
// ever one version to be missing.
func NewCipher(rawKey string) (*Cipher, error) {
	if strings.TrimSpace(rawKey) == "" {
		return nil, ErrNoEncryptionKey
	}
	return NewKeyring([]KeyEntry{{Version: LegacyKeyVersion, Key: rawKey}})
}

// NewKeyring builds a Cipher from an ordered list of keys. The first entry is
// the one new writes are sealed with; the rest are kept only to open rows
// written before them. Duplicate versions are refused: silently keeping one of
// two different keys under the same version is a decrypt failure that appears
// only on the rows the losing key wrote.
func NewKeyring(entries []KeyEntry) (*Cipher, error) {
	if len(entries) == 0 {
		return nil, ErrNoEncryptionKey
	}
	c := &Cipher{byVer: map[uint8]cipher.AEAD{}}
	for i, e := range entries {
		if strings.TrimSpace(e.Key) == "" {
			return nil, fmt.Errorf("credential key version %d is empty", e.Version)
		}
		if _, dup := c.byVer[e.Version]; dup {
			return nil, fmt.Errorf("credential key version %d is configured twice", e.Version)
		}
		gcm, err := newGCM(e.Key)
		if err != nil {
			return nil, err
		}
		c.byVer[e.Version] = gcm
		c.versions = append(c.versions, e.Version)
		if i == 0 {
			c.current, c.version = gcm, e.Version
		}
	}
	sort.Slice(c.versions, func(i, j int) bool { return c.versions[i] < c.versions[j] })
	return c, nil
}

func newGCM(rawKey string) (cipher.AEAD, error) {
	sum := sha256.Sum256([]byte(rawKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// NewCipherFromEnv builds the ring from the environment.
//
// CREDENTIAL_ENCRYPTION_KEYS is the rotation-aware form: a comma-separated list
// of version:key, most recent first —
//
//	CREDENTIAL_ENCRYPTION_KEYS="3:<new>,2:<previous>,1:<original>"
//
// The single-key CREDENTIAL_ENCRYPTION_KEY is still read, as version 1, so an
// existing deployment keeps working unchanged; the moment a second key is
// needed, the operator moves to the list form.
func NewCipherFromEnv() (*Cipher, error) {
	if list := strings.TrimSpace(os.Getenv("CREDENTIAL_ENCRYPTION_KEYS")); list != "" {
		entries, err := ParseKeyList(list)
		if err != nil {
			return nil, err
		}
		return NewKeyring(entries)
	}
	return NewCipher(os.Getenv("CREDENTIAL_ENCRYPTION_KEY"))
}

// ParseKeyList reads the "version:key,version:key" form. The key may contain
// colons; only the first one separates the fields.
func ParseKeyList(list string) ([]KeyEntry, error) {
	var entries []KeyEntry
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		verStr, key, ok := strings.Cut(part, ":")
		if !ok {
			return nil, fmt.Errorf("credential key %q is not in version:key form", part)
		}
		v, err := strconv.ParseUint(strings.TrimSpace(verStr), 10, 8)
		if err != nil || v == 0 {
			return nil, fmt.Errorf("credential key %q has a version that is not a number in 1..255", part)
		}
		entries = append(entries, KeyEntry{Version: uint8(v), Key: key})
	}
	if len(entries) == 0 {
		return nil, ErrNoEncryptionKey
	}
	return entries, nil
}

// CurrentVersion is the version new writes are sealed with.
func (c *Cipher) CurrentVersion() uint8 { return c.version }

// Encrypt seals plaintext under the current key, returning
// magic || version || nonce || ciphertext.
func (c *Cipher) Encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, c.current.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(keyMagic)+1+len(nonce)+len(plaintext)+c.current.Overhead())
	out = append(out, keyMagic...)
	out = append(out, c.version)
	out = append(out, nonce...)
	return c.current.Seal(out, nonce, plaintext, nil), nil
}

// EncryptString is a convenience wrapper over Encrypt.
func (c *Cipher) EncryptString(s string) ([]byte, error) { return c.Encrypt([]byte(s)) }

// Version reports the key version a stored blob was sealed with, and whether it
// is in the versioned format at all. A legacy blob reports
// (LegacyKeyVersion, true).
func (c *Cipher) Version(data []byte) (uint8, bool) {
	if !hasMagic(data) {
		return LegacyKeyVersion, true
	}
	return data[len(keyMagic)], true
}

// NeedsReseal reports whether a stored blob was sealed with an older key than
// the current one and should be brought forward. A blob the ring cannot read at
// all also reports true: it is a blob the reseal job has to look at.
func (c *Cipher) NeedsReseal(data []byte) bool {
	v, ok := c.Version(data)
	return !ok || v != c.version
}

// Reseal opens a stored blob — under whatever key sealed it — and seals it
// again under the current key. The second return is false when the blob was
// already current, so a caller can skip the write rather than rewrite every row
// on every pass.
func (c *Cipher) Reseal(data []byte) ([]byte, bool, error) {
	if v, ok := c.Version(data); ok && v == c.version {
		return data, false, nil
	}
	plain, err := c.Decrypt(data)
	if err != nil {
		return nil, false, err
	}
	out, err := c.Encrypt(plain)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// Decrypt opens data produced by Encrypt, from any key in the ring.
func (c *Cipher) Decrypt(data []byte) ([]byte, error) {
	if !hasMagic(data) {
		// Legacy: written before keys had versions, so it is the version-1 key.
		gcm, ok := c.byVer[LegacyKeyVersion]
		if !ok {
			return nil, fmt.Errorf("%w: the blob predates key versioning and key %d is not configured",
				ErrUnknownKeyVersion, LegacyKeyVersion)
		}
		return open(gcm, data)
	}
	version := data[len(keyMagic)]
	gcm, ok := c.byVer[version]
	if !ok {
		return nil, fmt.Errorf("%w: %d (configured: %v) — re-seal with the old key before dropping it",
			ErrUnknownKeyVersion, version, c.versions)
	}
	return open(gcm, data[len(keyMagic)+1:])
}

func open(gcm cipher.AEAD, body []byte) ([]byte, error) {
	ns := gcm.NonceSize()
	if len(body) < ns {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ct := body[:ns], body[ns:]
	return gcm.Open(nil, nonce, ct, nil)
}

func hasMagic(data []byte) bool {
	if len(data) < len(keyMagic)+1 {
		return false
	}
	for i, b := range keyMagic {
		if data[i] != b {
			return false
		}
	}
	return true
}

// DecryptString is a convenience wrapper over Decrypt.
func (c *Cipher) DecryptString(data []byte) (string, error) {
	out, err := c.Decrypt(data)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
