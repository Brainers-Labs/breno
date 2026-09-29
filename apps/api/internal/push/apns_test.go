package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testAPNSKey(t *testing.T) ([]byte, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), key
}

// The signature is what actually has to be right here — a malformed R||S
// encoding would silently fail every real push, so this verifies it
// cryptographically against the key's own public half rather than trusting
// the encoding logic by inspection.
func TestAPNSJWTIsValidlySignedES256(t *testing.T) {
	pemBytes, key := testAPNSKey(t)
	a, err := newAPNSSender(Config{APNSKeyID: "K1", APNSTeamID: "T1", APNSBundleID: "ai.breno.app", APNSPrivateKeyPEM: pemBytes, APNSSandbox: true})
	if err != nil {
		t.Fatal(err)
	}

	token, err := a.jwt()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT segments, got %d", len(parts))
	}

	signingInput := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != 64 {
		t.Fatalf("expected a 64-byte raw R||S signature, got %d bytes", len(sig))
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	digest := sha256.Sum256([]byte(signingInput))
	if !ecdsa.Verify(&key.PublicKey, digest[:], r, s) {
		t.Fatal("JWT signature does not verify against the signing key's own public key")
	}

	token2, err := a.jwt()
	if err != nil {
		t.Fatal(err)
	}
	if token2 != token {
		t.Fatal("expected the cached token to be reused within the reuse window, got a different one")
	}
}

func TestAPNSSendRequestShape(t *testing.T) {
	var gotPath, gotAuth, gotTopic, gotPushType, gotBody string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("authorization")
		gotTopic = r.Header.Get("apns-topic")
		gotPushType = r.Header.Get("apns-push-type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	pemBytes, _ := testAPNSKey(t)
	a, err := newAPNSSender(Config{APNSKeyID: "K1", APNSTeamID: "T1", APNSBundleID: "ai.breno.app", APNSPrivateKeyPEM: pemBytes, APNSSandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	a.client = server.Client()
	a.host = strings.TrimPrefix(server.URL, "https://")

	err = a.send(context.Background(), "device-token-123", Notification{Title: "Approval needed", Body: "Tap to review.", Data: map[string]string{"type": "approval"}})
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != "/3/device/device-token-123" {
		t.Errorf("path = %q", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "bearer ") {
		t.Errorf("authorization = %q", gotAuth)
	}
	if gotTopic != "ai.breno.app" {
		t.Errorf("apns-topic = %q", gotTopic)
	}
	if gotPushType != "alert" {
		t.Errorf("apns-push-type = %q", gotPushType)
	}
	if !strings.Contains(gotBody, `"title":"Approval needed"`) || !strings.Contains(gotBody, `"type":"approval"`) {
		t.Errorf("body = %q", gotBody)
	}
}

func TestAPNSSendSurfacesServerError(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(`{"reason":"Unregistered"}`))
	}))
	defer server.Close()

	pemBytes, _ := testAPNSKey(t)
	a, err := newAPNSSender(Config{APNSKeyID: "K1", APNSTeamID: "T1", APNSBundleID: "ai.breno.app", APNSPrivateKeyPEM: pemBytes, APNSSandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	a.client = server.Client()
	a.host = strings.TrimPrefix(server.URL, "https://")

	err = a.send(context.Background(), "stale-token", Notification{Title: "Hi", Body: "there"})
	if err == nil {
		t.Fatal("expected an error for a 410 response")
	}
	if !strings.Contains(err.Error(), "410") || !strings.Contains(err.Error(), "Unregistered") {
		t.Errorf("error = %q, want it to surface the status and body", err.Error())
	}
}

func TestNewAPNSSenderRejectsBadKey(t *testing.T) {
	if _, err := newAPNSSender(Config{APNSKeyID: "K1", APNSTeamID: "T1", APNSBundleID: "b", APNSPrivateKeyPEM: []byte("not a pem")}); err == nil {
		t.Fatal("expected an error for a non-PEM key")
	}
}
