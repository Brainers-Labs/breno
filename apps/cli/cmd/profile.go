package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"company-brain/cli/internal/config"
)

var (
	profileCmd = &cobra.Command{
		Use:   "profile",
		Short: "Manage CLI configuration profiles",
	}

	profileListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all configured profiles",
		Run: func(cmd *cobra.Command, args []string) {
			cfgManager := globalCtx.Config.(*config.Manager)
			fc, err := cfgManager.Load()
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			// Format list as table
			type profileRow struct {
				Name    string `json:"name"`
				Active  string `json:"active"`
				APIURL  string `json:"api_url"`
				OrgID   string `json:"org_id"`
			}

			var rows []profileRow
			for k, p := range fc.Profiles {
				activeStr := ""
				if k == fc.DefaultProfile {
					activeStr = "*"
				}
				rows = append(rows, profileRow{
					Name:   k,
					Active: activeStr,
					APIURL: p.APIURL,
					OrgID:  p.Organization,
				})
			}
			globalCtx.Renderer.Render(rows, nil)
		},
	}

	profileSwitchCmd = &cobra.Command{
		Use:   "switch <profile-name>",
		Short: "Switch default active profile",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfgManager := globalCtx.Config.(*config.Manager)
			fc, err := cfgManager.Load()
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			profileNameArg := args[0]
			if _, ok := fc.Profiles[profileNameArg]; !ok {
				globalCtx.Renderer.Render(nil, fmt.Errorf("profile '%s' does not exist", profileNameArg))
				return
			}

			_ = cfgManager.Set("default_profile", profileNameArg)
			if errSave := cfgManager.Save(); errSave != nil {
				globalCtx.Renderer.Render(nil, errSave)
				return
			}

			fmt.Printf("Successfully switched default profile to '%s'.\n", profileNameArg)
		},
	}

	profileCreateCmd = &cobra.Command{
		Use:   "create <profile-name>",
		Short: "Create a new configuration profile",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfgManager := globalCtx.Config.(*config.Manager)
			fc, err := cfgManager.Load()
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			profileNameArg := args[0]
			if _, ok := fc.Profiles[profileNameArg]; ok {
				globalCtx.Renderer.Render(nil, fmt.Errorf("profile '%s' already exists", profileNameArg))
				return
			}

			// Add a default template for the new profile
			fc.Profiles[profileNameArg] = config.Profile{
				APIURL:       "http://localhost:8080",
				Organization: "default-org",
				Auth:         "keychain",
				Output:       "table",
			}

			_ = cfgManager.Set("profiles", fc.Profiles)
			if errSave := cfgManager.Save(); errSave != nil {
				globalCtx.Renderer.Render(nil, errSave)
				return
			}

			fmt.Printf("Successfully created profile '%s'. Configure it using 'brainers config set profiles.%s.api_url <url>'.\n", profileNameArg, profileNameArg)
		},
	}

	profileDeleteCmd = &cobra.Command{
		Use:   "delete <profile-name>",
		Short: "Delete a configuration profile",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			cfgManager := globalCtx.Config.(*config.Manager)
			fc, err := cfgManager.Load()
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			profileNameArg := args[0]
			if _, ok := fc.Profiles[profileNameArg]; !ok {
				globalCtx.Renderer.Render(nil, fmt.Errorf("profile '%s' does not exist", profileNameArg))
				return
			}

			if profileNameArg == fc.DefaultProfile {
				globalCtx.Renderer.Render(nil, fmt.Errorf("cannot delete default active profile. Switch profiles first"))
				return
			}

			delete(fc.Profiles, profileNameArg)
			_ = cfgManager.Set("profiles", fc.Profiles)
			if errSave := cfgManager.Save(); errSave != nil {
				globalCtx.Renderer.Render(nil, errSave)
				return
			}

			fmt.Printf("Successfully deleted profile '%s'.\n", profileNameArg)
		},
	}
)

func init() {
	profileCmd.AddCommand(profileListCmd)
	profileCmd.AddCommand(profileSwitchCmd)
	profileCmd.AddCommand(profileCreateCmd)
	profileCmd.AddCommand(profileDeleteCmd)
	rootCmd.AddCommand(profileCmd)
}
