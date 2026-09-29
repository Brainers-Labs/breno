package mcpgateway

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func devClient() *Client { return NewClient(Options{AllowPrivate: true}) }

func TestDiscoverAndCall(t *testing.T) {
	for _, sse := range []bool{false, true} {
		f := &fakeMCP{token: "tok", sse: sse, tools: testTools(), pageSize: 2}
		url := startFake(t, f)
		c := devClient()

		info, tools, err := c.Discover(context.Background(), url, "tok")
		if err != nil {
			t.Fatalf("sse=%v discover: %v", sse, err)
		}
		if info.Name != "fake" || len(tools) != 3 || tools[2].Name != "delete_project" {
			t.Fatalf("sse=%v info %+v tools %+v", sse, info, tools)
		}
		if f.lastProto != ProtocolVersion || f.deleted != 1 {
			t.Fatalf("protocol header %q, sessions closed %d", f.lastProto, f.deleted)
		}

		res, err := c.Call(context.Background(), url, "tok", "create_issue", json.RawMessage(`{"title":"Ship"}`))
		if err != nil || res.IsError || res.Text() != "created ENG-7" {
			t.Fatalf("sse=%v call %+v %v", sse, res, err)
		}
		if f.calls[0]["name"] != "create_issue" || f.calls[0]["arguments"].(map[string]any)["title"] != "Ship" {
			t.Fatalf("call params %+v", f.calls[0])
		}

		var rpc *RPCError
		if _, err := c.Call(context.Background(), url, "tok", "missing", nil); !errors.As(err, &rpc) || rpc.Code != -32602 {
			t.Fatalf("sse=%v rpc error: %v", sse, err)
		}
	}
}

func TestCredentialsRefused(t *testing.T) {
	url := startFake(t, &fakeMCP{token: "right"})
	if _, _, err := devClient().Discover(context.Background(), url, "wrong"); err == nil || !strings.Contains(err.Error(), "refused the credentials") {
		t.Fatalf("err = %v", err)
	}
}

// Without the development override, Breno never calls local or private
// addresses, and never over plain http.
func TestPrivateNetworksBlocked(t *testing.T) {
	c := NewClient(Options{})
	if _, err := c.CheckURL("http://example.com/mcp"); !errors.Is(err, ErrInsecureURL) {
		t.Fatalf("http: %v", err)
	}
	if _, err := c.CheckURL("https://user:pw@example.com/mcp"); err == nil {
		t.Fatal("credentials in the URL must be refused")
	}
	for _, target := range []string{"https://127.0.0.1:9/mcp", "https://10.0.0.8/mcp", "https://169.254.169.254/latest", "https://[::1]:9/mcp", "https://localhost:9/mcp"} {
		if _, _, err := c.Discover(context.Background(), target, ""); !errors.Is(err, ErrBlockedAddress) {
			t.Fatalf("%s: %v", target, err)
		}
	}
}
