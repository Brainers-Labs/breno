package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/config"
	"company-brain/cli/internal/mcpproxy"
	"github.com/spf13/cobra"
)

var (
	mcpToken    string
	mcpEndpoint string

	serveCmd = &cobra.Command{
		Use:   "serve",
		Short: "Start local bridges (MCP over stdio)",
	}

	serveMcpCmd = &cobra.Command{
		Use:   "mcp",
		Short: "Bridge a local MCP client (stdio) to your Breno knowledge",
		Long: `Runs an MCP server on stdio for clients that launch a command (Claude Desktop,
Cursor, Claude Code). Every message is forwarded to Breno's MCP endpoint
(Streamable HTTP) with a scoped MCP token, so the client gets exactly the real
tools that token's scopes grant — search, fetch, list_documents, list_sources
(read), ask_knowledge (ask), export_knowledge (export), capture_note and
capture_url (write) — under the same permissions as the token's owner.

Create a token in Breno → Connect AI, then either pass --token or set
BRENO_MCP_TOKEN. The endpoint defaults to <profile api_url>/mcp/external;
override it with --url or BRENO_MCP_URL (e.g. https://api.example.com/mcp).

Example (Claude Desktop config):
  {"mcpServers": {"breno": {"command": "breno", "args": ["serve", "mcp"],
    "env": {"BRENO_MCP_TOKEN": "sirmx_mcp_..."}}}}`,
		RunE: func(cmd *cobra.Command, args []string) error {
			token := firstNonEmpty(mcpToken, os.Getenv("BRENO_MCP_TOKEN"), storedOAuthToken())
			if token == "" {
				return fmt.Errorf("an MCP token is required: create one in Breno → Connect AI and pass --token or set BRENO_MCP_TOKEN")
			}
			if !strings.HasPrefix(token, "sirmx_mcp_") {
				return fmt.Errorf("that is not an MCP token (they start with sirmx_mcp_); create one in Breno → Connect AI")
			}
			endpoint := firstNonEmpty(mcpEndpoint, os.Getenv("BRENO_MCP_URL"))
			if endpoint == "" {
				endpoint = strings.TrimRight(globalCtx.Client.GetBaseURL(), "/") + "/mcp/external"
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			p := &mcpproxy.Proxy{Endpoint: endpoint, Token: token, Log: os.Stderr}
			globalCtx.Logger.Printf("MCP stdio bridge → %s", endpoint)
			return p.Run(ctx, os.Stdin, os.Stdout)
		},
	}
)

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// storedOAuthToken reads the browser sign-in credential ('breno login') —
// its access token is an ordinary MCP personal token, so the bridge can
// use it directly. Missing storage is not an error here; the command
// handles the truly-empty case with an honest message.
func storedOAuthToken() string {
	if globalCtx == nil {
		return ""
	}
	cfgManager, ok := globalCtx.Config.(*config.Manager)
	if !ok {
		return ""
	}
	cred, err := auth.NewStore(cfgManager.ConfigDir()).GetOAuthToken(globalCtx.ProfileName)
	if err != nil {
		return ""
	}
	return cred.AccessToken
}

func init() {
	serveMcpCmd.Flags().StringVar(&mcpToken, "token", "", "MCP token (sirmx_mcp_…); default $BRENO_MCP_TOKEN")
	serveMcpCmd.Flags().StringVar(&mcpEndpoint, "url", "", "MCP endpoint; default $BRENO_MCP_URL or <api_url>/mcp/external")
	serveCmd.AddCommand(serveMcpCmd)
	rootCmd.AddCommand(serveCmd)
}
