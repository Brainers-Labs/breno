package cmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/config"
	"company-brain/cli/internal/oauthlogin"
	"github.com/spf13/cobra"
)

// login signs the user in with a browser: OAuth 2.1 + PKCE over a loopback
// redirect (RFC 8252). It stores an MCP-scoped personal access token and
// its refresh token in the OS keyring. There is no password prompt: the
// credentials belong to the web app's sign-in and consent screens.
var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Sign in with your browser (OAuth) and store the token securely",
	Long: `Signs you in to the active profile with a browser sign-in and consent screen
(OAuth 2.1 with PKCE, RFC 8252). The CLI registers itself dynamically, starts a
temporary listener on 127.0.0.1, opens your browser, and receives an MCP-scoped
personal access token plus a refresh token after you approve on the consent
screen. No password ever passes through the terminal.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfgManager := globalCtx.Config.(*config.Manager)
		authStore := auth.NewStore(cfgManager.ConfigDir())

		state := make([]byte, 16)
		if _, err := rand.Read(state); err != nil {
			return fmt.Errorf("could not generate sign-in state: %v", err)
		}

		timeout := 5 * time.Minute
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		ts, err := oauthlogin.Run(ctx, &http.Client{Timeout: timeout}, globalCtx.Client.GetBaseURL(),
			"read ask export write", timeout, hex.EncodeToString(state), func(format string, args ...interface{}) {
				fmt.Fprintf(globalCtx.Stdout, format, args...)
			})
		if err != nil {
			fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", err)
			return errSilent
		}

		cred := auth.OAuthCredential{
			AccessToken:  ts.AccessToken,
			TokenType:    ts.TokenType,
			ExpiresAt:    time.Now().Add(time.Duration(ts.ExpiresIn) * time.Second),
			RefreshToken: ts.RefreshToken,
			Scope:        ts.Scope,
			ClientID:     ts.ClientID,
			IssuedAt:     time.Now(),
		}
		if err := authStore.SaveOAuthToken(globalCtx.ProfileName, cred); err != nil {
			globalCtx.Renderer.Render(nil, fmt.Errorf("signed in, but the token could not be stored securely: %v", err))
			return errSilent
		}

		globalCtx.Client.SetToken(ts.AccessToken)
		scopes := strings.TrimSpace(cred.Scope)
		fmt.Fprintf(globalCtx.Stdout, "Signed in. Token stored in your OS keyring (fallback: encrypted file in ~/.breno).\n")
		if scopes != "" {
			fmt.Fprintf(globalCtx.Stdout, "Approved scopes: %s\n", scopes)
		}
		if cred.ExpiresAt.After(time.Time{}) {
			fmt.Fprintf(globalCtx.Stdout, "Access token renewals: automatic while a refresh token is held; run 'breno logout' to revoke locally.\n")
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(loginCmd)
}
