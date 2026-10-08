package protocol

// Protocol versions this server speaks, newest first. LatestProtocolVersion
// is offered to a client that asks for one we don't support (the spec's
// negotiation: the client then decides whether it can continue).
const (
	ProtocolVersion20250618 = "2025-06-18"
	ProtocolVersion20250326 = "2025-03-26"
	ProtocolVersion20241105 = "2024-11-05"
	LatestProtocolVersion   = ProtocolVersion20250618
)

// SupportedProtocolVersions lists every version accepted on the wire.
var SupportedProtocolVersions = []string{ProtocolVersion20250618, ProtocolVersion20250326, ProtocolVersion20241105}

// IsSupportedVersion reports whether v is a version this server speaks.
func IsSupportedVersion(v string) bool {
	for _, s := range SupportedProtocolVersions {
		if s == v {
			return true
		}
	}
	return false
}

// NegotiateVersion returns the version to use for a client that requested v.
func NegotiateVersion(v string) string {
	if IsSupportedVersion(v) {
		return v
	}
	return LatestProtocolVersion
}

// AllowsBatching reports whether JSON-RPC batches are part of version v
// (added in 2025-03-26, removed again in 2025-06-18).
func AllowsBatching(v string) bool { return v != ProtocolVersion20250618 }

// IsRequest: a message with a method and an id expects a response.
func (m *JSONRPCMessage) IsRequest() bool { return m.Method != "" && m.ID != nil }

// IsNotification: a method without an id expects no response.
func (m *JSONRPCMessage) IsNotification() bool { return m.Method != "" && m.ID == nil }
