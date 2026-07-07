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

	// Establish a default CLI power-user tenant session for stdio integration
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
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
