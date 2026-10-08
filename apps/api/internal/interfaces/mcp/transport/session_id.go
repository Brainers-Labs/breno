package transport

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Session ids are self-validating: Mcp-Session-Id = payload "." HMAC, where
// the payload names the session, the workspace and user it was opened for,
// the negotiated protocol version and an expiry. Any replica holding the
// shared secret can validate one without a lookup, so requests need no
// sticky routing. The only shared state is the set of sessions a client
// ended early with DELETE (SessionEnder, in Redis), and a lost entry there
// is harmless: a session grants nothing by itself — every request is still
// authorized by its bearer token.

var errBadSession = errors.New("mcp: unknown or expired session")

type sessionClaims struct {
	SID     string `json:"s"`
	OrgID   string `json:"o"`
	UserID  string `json:"u"`
	Version string `json:"v"`
	Expires int64  `json:"e"`
}

// SessionCodec mints and verifies session ids.
type SessionCodec struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewSessionCodec builds a codec. An empty secret gets a random one (valid
// for this process only — fine for one replica, wrong for several).
func NewSessionCodec(secret []byte, ttl time.Duration) *SessionCodec {
	if len(secret) == 0 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("breno-mcp-session-v1"))
	return &SessionCodec{secret: mac.Sum(nil), ttl: ttl, now: time.Now}
}

func (c *SessionCodec) sign(payload string) string {
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Mint returns a new session id for org/user at the negotiated version.
func (c *SessionCodec) Mint(orgID, userID uuid.UUID, version string) (string, sessionClaims) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	cl := sessionClaims{SID: hex.EncodeToString(b), OrgID: orgID.String(), UserID: userID.String(),
		Version: version, Expires: c.now().Add(c.ttl).Unix()}
	raw, _ := json.Marshal(cl)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + c.sign(payload), cl
}

// Verify checks the signature and expiry and that the session belongs to
// org/user (a session id is useless with another user's token).
func (c *SessionCodec) Verify(id string, orgID, userID uuid.UUID) (sessionClaims, error) {
	var cl sessionClaims
	payload, sig, ok := strings.Cut(id, ".")
	if !ok || len(id) > 1024 || !hmac.Equal([]byte(sig), []byte(c.sign(payload))) {
		return cl, errBadSession
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &cl) != nil {
		return cl, errBadSession
	}
	if c.now().Unix() > cl.Expires || cl.OrgID != orgID.String() || cl.UserID != userID.String() {
		return cl, errBadSession
	}
	return cl, nil
}

// remaining is how long the session would still live.
func (c *SessionCodec) remaining(cl sessionClaims) time.Duration {
	d := time.Until(time.Unix(cl.Expires, 0))
	if d < time.Second {
		d = time.Second
	}
	return d
}

// SessionEnder records sessions a client terminated (DELETE).
type SessionEnder interface {
	End(ctx context.Context, sid string, ttl time.Duration) error
	Ended(ctx context.Context, sid string) (bool, error)
}

// MemorySessionEnder is a single-replica SessionEnder.
type MemorySessionEnder struct {
	mu    sync.Mutex
	ended map[string]time.Time
}

func NewMemorySessionEnder() *MemorySessionEnder {
	return &MemorySessionEnder{ended: map[string]time.Time{}}
}

func (m *MemorySessionEnder) End(_ context.Context, sid string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for k, exp := range m.ended { // lazy sweep
		if now.After(exp) {
			delete(m.ended, k)
		}
	}
	m.ended[sid] = now.Add(ttl)
	return nil
}

func (m *MemorySessionEnder) Ended(_ context.Context, sid string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	exp, ok := m.ended[sid]
	return ok && time.Now().Before(exp), nil
}

// RedisSessionEnder shares ended sessions across replicas.
type RedisSessionEnder struct{ rdb *redis.Client }

func NewRedisSessionEnder(rdb *redis.Client) *RedisSessionEnder { return &RedisSessionEnder{rdb: rdb} }

func redisEndedKey(sid string) string { return "mcp:session:ended:" + sid }

func (r *RedisSessionEnder) End(ctx context.Context, sid string, ttl time.Duration) error {
	return r.rdb.Set(ctx, redisEndedKey(sid), "1", ttl).Err()
}

func (r *RedisSessionEnder) Ended(ctx context.Context, sid string) (bool, error) {
	n, err := r.rdb.Exists(ctx, redisEndedKey(sid)).Result()
	return n > 0, err
}
