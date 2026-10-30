package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"company-brain/cli/internal/config"
	"github.com/spf13/cobra"
)

// MCP token management rides the session-authenticated REST routes
// (GET/POST /api/v1/mcp/tokens, DELETE /api/v1/mcp/tokens/{id}). The
// browser sign-in credential cannot do this: it is an MCP personal token
// and the API refuses it on session routes by design, so these commands
// take a one-off session login (--email + --password-stdin) or a session
// token (--session-token) and use it only for the duration of the
// command. Nothing is stored.

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Create, list and revoke MCP personal access tokens",
}

var mcpTokenCmd = &cobra.Command{
	Use:   "token",
	Short: "Create, list and revoke MCP personal access tokens",
}

var mcpTokenCreateCmd = &cobra.Command{
	Use:   "create --name <name> --scopes read,ask[,export][,write] [--ttl-days N]",
	Short: "Create an MCP personal access token; the value is printed once and never stored",
	Long: `Creates a personal access token (sirmx_mcp_...) through Breno's session
routes. The token value is shown exactly once — the API only stores a hash —
so copy it immediately.

Authentication is a one-off workspace session: pass --email and pipe the
password on stdin with --password-stdin, or pass --session-token. Neither is
stored by the CLI.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		scopesFlag, _ := cmd.Flags().GetString("scopes")
		ttl, _ := cmd.Flags().GetInt("ttl-days")
		if name == "" {
			return sessionErr("--name is required")
		}
		scopes := splitCSV(scopesFlag)
		if len(scopes) == 0 {
			return sessionErr("--scopes is required (any of read, ask, export, write)")
		}

		session, err := sessionForCommand(cmd)
		if err != nil {
			return err
		}
		body := map[string]interface{}{"name": name, "scopes": scopes}
		if ttl > 0 {
			body["ttl_days"] = ttl
		}
		return withSession(session, func(c sessionClient) error {
			raw, err := c.Post("/api/v1/mcp/tokens", body)
			if err != nil {
				return printErrf("%v", err)
			}
			var resp struct {
				Token struct {
					ID        string   `json:"id"`
					Name      string   `json:"name"`
					Scopes    []string `json:"scopes"`
					Token     string   `json:"token,omitempty"`
					ExpiresAt string   `json:"expires_at,omitempty"`
				} `json:"token"`
			}
			if err := json.Unmarshal(raw, &resp); err != nil {
				return fmt.Errorf("unexpected response shape from /api/v1/mcp/tokens: %v", err)
			}
			if resp.Token.Token == "" {
				return fmt.Errorf("the API did not return the token value, so nothing can be shown; check the Connect AI page")
			}
			fmt.Fprintf(globalCtx.Stdout, "Token created (id %s). Copy it now: it is not recoverable and the CLI does not keep it.\n%s\n", resp.Token.ID, resp.Token.Token)
			return nil
		})
	},
}

var mcpTokenListCmd = &cobra.Command{
	Use:   "list",
	Short: "List MCP personal access tokens (the API never returns token values)",
	RunE: func(cmd *cobra.Command, args []string) error {
		session, err := sessionForCommand(cmd)
		if err != nil {
			return err
		}
		return withSession(session, func(c sessionClient) error {
			raw, err := c.Get("/api/v1/mcp/tokens", nil)
			if err != nil {
				return printErrf("%v", err)
			}
			var resp struct {
				Tokens []struct {
					ID         string   `json:"id"`
					Name       string   `json:"name"`
					Scopes     []string `json:"scopes"`
					CreatedAt  string   `json:"created_at"`
					ExpiresAt  string   `json:"expires_at,omitempty"`
					LastUsedAt string   `json:"last_used_at,omitempty"`
				} `json:"tokens"`
			}
			if err := json.Unmarshal(raw, &resp); err != nil {
				return fmt.Errorf("unexpected response shape from /api/v1/mcp/tokens: %v", err)
			}
			if isMachineFormat() {
				globalCtx.Renderer.Render(resp.Tokens, nil)
				return nil
			}
			if len(resp.Tokens) == 0 {
				fmt.Fprintln(globalCtx.Stdout, "No MCP tokens exist for this workspace.")
				return nil
			}
			fmt.Fprintln(globalCtx.Stdout, "ID                NAME                 SCOPES                    EXPIRES")
			for _, t := range resp.Tokens {
				fmt.Fprintf(globalCtx.Stdout, "%-17s %-20s %-25s %s\n", t.ID, t.Name, strings.Join(t.Scopes, ","), t.ExpiresAt)
			}
			return nil
		})
	},
}

var mcpTokenRevokeCmd = &cobra.Command{
	Use:   "revoke <token-id>",
	Short: "Revoke an MCP personal access token; every bridge or connector using it stops working at once",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		session, err := sessionForCommand(cmd)
		if err != nil {
			return err
		}
		return withSession(session, func(c sessionClient) error {
			raw, err := c.Delete("/api/v1/mcp/tokens/" + args[0])
			if err != nil {
				return printErrf("%v", err)
			}
			var resp struct {
				Revoked bool `json:"revoked"`
			}
			if err := json.Unmarshal(raw, &resp); err != nil || !resp.Revoked {
				return fmt.Errorf("the API did not confirm the revocation")
			}
			fmt.Fprintf(globalCtx.Stdout, "Token %s revoked.\n", args[0])
			return nil
		})
	},
}

/* --------------------------------------------------- session plumbing */

type tokenSession struct {
	token string
}

type sessionClient interface {
	Get(path string, query map[string]string) ([]byte, error)
	Post(path string, body interface{}) ([]byte, error)
	Delete(path string) ([]byte, error)
}

func isMachineFormat() bool {
	switch globalCtx.Renderer.Format() {
	case "json", "yaml", "csv":
		return true
	}
	return false
}

func sessionErr(msg string) error {
	fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", fmt.Errorf("%s", msg))
	return errSilent
}

// printErrf renders an error once and returns the silent sentinel that
// still fails the process.
func printErrf(format string, args ...interface{}) error {
	fmt.Fprintf(globalCtx.Stderr, "Error: "+format+"\n", args...)
	return errSilent
}

func sessionForCommand(cmd *cobra.Command) (tokenSession, error) {
	email, _ := cmd.Flags().GetString("email")
	passwordStdin, _ := cmd.Flags().GetBool("password-stdin")
	sessionToken, _ := cmd.Flags().GetString("session-token")

	if t := firstNonEmpty(sessionToken, os.Getenv("BRENO_SESSION_TOKEN")); t != "" {
		return tokenSession{token: t}, nil
	}
	if email == "" || !passwordStdin {
		return tokenSession{}, printErrf("MCP token management needs a workspace session: pass --email and --password-stdin (pipe the password in), or --session-token; or create tokens in the web app's Connect AI")
	}

	passwordRaw, err := io.ReadAll(globalCtx.Stdin)
	if err != nil {
		return tokenSession{}, printErrf("could not read the password from stdin: %v", err)
	}
	password := strings.TrimSpace(string(passwordRaw))
	if password == "" {
		return tokenSession{}, printErrf("the piped password is empty")
	}

	// One-off session login against the same /auth/login the web app uses.
	// The returned tokens are used for this command only and never written
	// to disk or the keyring.
	raw, err := globalCtx.Client.Post("/auth/login", map[string]string{"email": email, "password": password})
	if err != nil {
		return tokenSession{}, printErrf("session login failed: %v", err)
	}
	var resp struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || resp.Data.AccessToken == "" {
		return tokenSession{}, printErrf("session login returned an unexpected response")
	}
	return tokenSession{token: resp.Data.AccessToken}, nil
}

func withSession(s tokenSession, fn func(sessionClient) error) error {
	if _, ok := globalCtx.Config.(*config.Manager); !ok {
		return printErrf("no configuration loaded")
	}
	c := globalCtx.Client
	prev := c.GetToken()
	c.SetToken(s.token)
	defer c.SetToken(prev)
	return fn(c)
}

func init() {
	mcpTokenCreateCmd.Flags().String("name", "", "token name, shown in Connect AI (required)")
	mcpTokenCreateCmd.Flags().String("scopes", "", "comma-separated scopes: read, ask, export, write (required)")
	mcpTokenCreateCmd.Flags().Int("ttl-days", 0, "expiry in days; 0 = no expiry")
	for _, c := range []*cobra.Command{mcpTokenCreateCmd, mcpTokenListCmd, mcpTokenRevokeCmd} {
		c.Flags().String("email", "", "workspace email for a one-off session login")
		c.Flags().Bool("password-stdin", false, "read the password from stdin (piped, never echoed)")
		c.Flags().String("session-token", "", "use this session token instead of logging in")
	}
	mcpTokenCmd.AddCommand(mcpTokenCreateCmd, mcpTokenListCmd, mcpTokenRevokeCmd)
	mcpCmd.AddCommand(mcpTokenCmd)
	rootCmd.AddCommand(mcpCmd)
}
