package cmd

import (
	"fmt"

	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/config"
	"github.com/spf13/cobra"
)

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Log out and clear stored tokens for active profile",
	Run: func(cmd *cobra.Command, args []string) {
		globalCtx.Logger.Println("Running logout command")

		cfgManager := globalCtx.Config.(*config.Manager)
		authStore := auth.NewStore(cfgManager.ConfigDir())

		// Remove session and OAuth sign-in credentials from the store.
		if err := authStore.DeleteToken(globalCtx.ProfileName); err != nil {
			globalCtx.Renderer.Render(nil, fmt.Errorf("failed to clear access token: %w", err))
			return
		}
		_ = authStore.DeleteOAuthToken(globalCtx.ProfileName) // missing file/keyring entry is fine on logout

		globalCtx.Client.SetToken("")

		fmt.Printf("Logged out successfully from profile '%s'. Local tokens cleared.\n", globalCtx.ProfileName)
	},
}

func init() {
	rootCmd.AddCommand(logoutCmd)
}
