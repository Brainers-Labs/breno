package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/server"
	"github.com/google/uuid"
)

type StdioTransport struct {
	mcpServer *server.Server
	in        io.Reader
	out       io.Writer
}

func NewStdioTransport(s *server.Server) *StdioTransport {
	return &StdioTransport{
		mcpServer: s,
		in:        os.Stdin,
		out:       os.Stdout,
	}
}

func (t *StdioTransport) Start(ctx context.Context) error {
	scanner := bufio.NewScanner(t.in)

	// stdio is a local, single-tenant transport (Claude Desktop / CLI) running
	// under the OS user's own credentials, so the tenant comes from the process
	// environment rather than a network identity. It is configurable (never a
	// silent hardcode); the fallback is the local dev tenant.
	orgID := envUUID("BRAINERS_ORG_ID", "00000000-0000-0000-0000-000000000001")
	userID := envUUID("BRAINERS_USER_ID", "00000000-0000-0000-0000-000000000002")
	sess := server.NewSession(orgID, userID)
	sessionCtx := server.ContextWithSession(ctx, sess)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var msg protocol.JSONRPCMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			errResp := protocol.NewErrorResponse(nil, protocol.ParseError, err.Error(), nil)
			t.writeResponse(errResp)
			continue
		}

		resp := t.mcpServer.HandleMessage(sessionCtx, &msg)
		if resp != nil {
			t.writeResponse(resp)
		}
	}

	return scanner.Err()
}

func (t *StdioTransport) writeResponse(resp *protocol.JSONRPCMessage) {
	bytes, err := json.Marshal(resp)
	if err == nil {
		_, _ = t.out.Write(bytes)
		_, _ = t.out.Write([]byte("\n"))
	}
}

// envUUID reads a UUID from the environment, falling back to def when the
// variable is unset or malformed.
func envUUID(key, def string) uuid.UUID {
	if v := os.Getenv(key); v != "" {
		if parsed, err := uuid.Parse(v); err == nil {
			return parsed
		}
	}
	return uuid.MustParse(def)
}
