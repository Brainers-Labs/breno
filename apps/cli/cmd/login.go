package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/config"
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate and log in to BrainersOS active profile",
	Run: func(cmd *cobra.Command, args []string) {
		globalCtx.Logger.Println("Running login command")

		reader := bufio.NewReader(globalCtx.Stdin)

		fmt.Print("Enter Email: ")
		email, _ := reader.ReadString('\n')
		email = strings.TrimSpace(email)

		fmt.Print("Enter Password: ")
		// In a production tool, you'd hide password input (e.g. using golang.org/x/term).
		// We'll read it directly for simplicity & broad standard stdin redirection compatibility in tests.
		password, _ := reader.ReadString('\n')
		password = strings.TrimSpace(password)

		payload := map[string]string{
			"email":    email,
			"password": password,
		}

		respBytes, err := globalCtx.Client.Post("/auth/login", payload)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}

		var result struct {
			Data struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
				OrgID        string `json:"org_id"`
				Role         string `json:"role"`
			} `json:"data"`
		}

		if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
			globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode login response: %w", errUnmarshal))
			return
		}

		// Store secure token
		cfgManager := globalCtx.Config.(*config.Manager)
		authStore := auth.NewStore(cfgManager.ConfigDir())
		if errSaveToken := authStore.SaveToken(globalCtx.ProfileName, result.Data.AccessToken); errSaveToken != nil {
			globalCtx.Renderer.Render(nil, fmt.Errorf("failed to save access token securely: %w", errSaveToken))
			return
		}

		// Update active client token
		globalCtx.Client.SetToken(result.Data.AccessToken)

		// Optionally update active organization in profile config
		fc, errLoad := cfgManager.Load()
		if errLoad == nil {
			if profile, ok := fc.Profiles[globalCtx.ProfileName]; ok {
				profile.Organization = result.Data.OrgID
				fc.Profiles[globalCtx.ProfileName] = profile
				_ = cfgManager.Set("profiles", fc.Profiles)
				_ = cfgManager.Save()
			}
		}

		fmt.Println("Login successful! Access token stored securely.")
	},
}

func init() {
	rootCmd.AddCommand(loginCmd)
}
