package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

const (
	serviceName = "brainersos"
)

type Store struct {
	cfgDir string
}

func NewStore(cfgDir string) *Store {
	return &Store{cfgDir: cfgDir}
}

func (s *Store) SaveToken(profile, token string) error {
	// Try OS Keyring first
	err := keyring.Set(serviceName, profile, token)
	if err == nil {
		return nil
	}

	// Graceful fallback: Encrypted local file
	return s.saveEncryptedFile(profile, token)
}

func (s *Store) GetToken(profile string) (string, error) {
	// Try OS Keyring first
	token, err := keyring.Get(serviceName, profile)
	if err == nil && token != "" {
		return token, nil
	}

	// Graceful fallback: Read encrypted local file
	return s.readEncryptedFile(profile)
}

func (s *Store) DeleteToken(profile string) error {
	keyringErr := keyring.Delete(serviceName, profile)
	
	fallbackPath := s.getFilePath(profile)
	fileErr := os.Remove(fallbackPath)
	
	if keyringErr != nil && os.IsNotExist(fileErr) {
		return keyringErr
	}
	return nil
}

func (s *Store) getFilePath(profile string) string {
	return filepath.Join(s.cfgDir, "cred_"+profile+".bin")
}

func (s *Store) saveEncryptedFile(profile, token string) error {
	key := s.deriveKey(profile)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(token), nil)
	return os.WriteFile(s.getFilePath(profile), []byte(hex.EncodeToString(ciphertext)), 0600)
}

func (s *Store) readEncryptedFile(profile string) (string, error) {
	filePath := s.getFilePath(profile)
	hexData, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}

	ciphertext, err := hex.DecodeString(string(hexData))
	if err != nil {
		return "", err
	}

	key := s.deriveKey(profile)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", io.ErrUnexpectedEOF
	}

	nonce, encryptedMessage := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, encryptedMessage, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

func (s *Store) deriveKey(profile string) []byte {
	// A simple derived machine/profile key combining host path and profile
	h, _ := os.UserHomeDir()
	hash := sha256.Sum256([]byte(h + serviceName + profile))
	return hash[:]
}
