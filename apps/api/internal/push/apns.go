package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"golang.org/x/net/http2"
)

// apnsSender speaks Apple's HTTP/2 provider API directly (token-based auth,
// an ES256-signed JWS per RFC 7515) — there's no APNs client already among
// this project's dependencies, and the wire format is small enough to write
// and verify directly (see apns_test.go's round-trip signature check against
// the derived public key) rather than pull in a new dependency for it.
type apnsSender struct {
	client   *http.Client
	keyID    string
	teamID   string
	bundleID string
	key      *ecdsa.PrivateKey
	host     string

	mu        sync.Mutex
	cachedJWT string
	cachedAt  time.Time
}

func newAPNSSender(cfg Config) (*apnsSender, error) {
	block, _ := pem.Decode(cfg.APNSPrivateKeyPEM)
	if block == nil {
		return nil, errors.New("APNS_PRIVATE_KEY: not a PEM block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("APNS_PRIVATE_KEY: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("APNS_PRIVATE_KEY: not an ECDSA (P-256) key — Apple's .p8 auth key is")
	}
	host := "api.push.apple.com"
	if cfg.APNSSandbox {
		host = "api.sandbox.push.apple.com"
	}
	return &apnsSender{
		client:   &http.Client{Transport: &http2.Transport{}, Timeout: 10 * time.Second},
		keyID:    cfg.APNSKeyID,
		teamID:   cfg.APNSTeamID,
		bundleID: cfg.APNSBundleID,
		key:      key,
		host:     host,
	}, nil
}

func base64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// jwt mints — and caches, per Apple's guidance to reuse a token across
// requests rather than mint one per call — the ES256 provider authentication
// token. The signature is the raw 64-byte R||S concatenation JWS requires,
// not the ASN.1 DER encoding ecdsa.SignASN1 would produce.
func (a *apnsSender) jwt() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cachedJWT != "" && time.Since(a.cachedAt) < 50*time.Minute {
		return a.cachedJWT, nil
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": a.keyID})
	claims, _ := json.Marshal(map[string]any{"iss": a.teamID, "iat": time.Now().Unix()})
	signingInput := base64url(header) + "." + base64url(claims)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, a.key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	token := signingInput + "." + base64url(sig)
	a.cachedJWT, a.cachedAt = token, time.Now()
	return token, nil
}

func (a *apnsSender) send(ctx context.Context, deviceToken string, n Notification) error {
	tok, err := a.jwt()
	if err != nil {
		return err
	}
	payload := map[string]any{
		"aps": map[string]any{
			"alert": map[string]string{"title": n.Title, "body": n.Body},
			"sound": "default",
		},
	}
	for k, v := range n.Data {
		payload[k] = v
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+a.host+"/3/device/"+deviceToken, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "bearer "+tok)
	req.Header.Set("apns-topic", a.bundleID)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("content-type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("apns %d: %s", resp.StatusCode, string(errBody))
	}
	return nil
}
