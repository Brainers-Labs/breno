package cmd

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"company-brain/cli/internal/config"
)

var (
	nonInteractive bool
	initCmd        = &cobra.Command{
		Use:   "init",
		Short: "Initialize default profiles configuration",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running config init")
			
			cfgManager := globalCtx.Config.(*config.Manager)
			
			if nonInteractive {
				// Simply trigger load which writes defaults if config is missing
				_, _ = cfgManager.Load()
				fmt.Println("Config initialized successfully with default profile 'local'.")
				return
			}

			// Interactive mode
			reader := bufio.NewReader(globalCtx.Stdin)
			fmt.Println("=== BrainersOS CLI Profile Initializer ===")
			
			fmt.Print("Enter API Server URL [http://localhost:8080/api/v1]: ")
			apiURL, _ := reader.ReadString('\n')
			apiURL = strings.TrimSpace(apiURL)
			if apiURL == "" {
				apiURL = "http://localhost:8080/api/v1"
			}

			fmt.Print("Enter Default Organization Name [default-org]: ")
			org, _ := reader.ReadString('\n')
			org = strings.TrimSpace(org)
			if org == "" {
				org = "default-org"
			}

			// Save to local profile
			fc := config.FileConfig{
				Version:        1,
				DefaultProfile: "local",
				Profiles: map[string]config.Profile{
					"local": {
						APIURL:       apiURL,
						Organization: org,
						Auth:         "keychain",
						Output:       "table",
					},
				},
			}

			_ = cfgManager.Set("version", fc.Version)
			_ = cfgManager.Set("default_profile", fc.DefaultProfile)
			_ = cfgManager.Set("profiles", fc.Profiles)
			
			if err := cfgManager.Save(); err != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to save config: %w", err))
				return
			}

			fmt.Println("Configuration successfully initialized and saved to config.yaml!")
		},
	}
)

func init() {
	initCmd.Flags().BoolVar(&nonInteractive, "non-interactive", false, "run non-interactively without prompt")
	rootCmd.AddCommand(initCmd)
}
