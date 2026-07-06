package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	configCmd = &cobra.Command{
		Use:   "config",
		Short: "Manage local configuration variables",
	}

	configGetCmd = &cobra.Command{
		Use:   "get <key>",
		Short: "Get configuration value by key",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			val := globalCtx.Config.Get(args[0])
			if val == nil {
				fmt.Printf("Key '%s' not set.\n", args[0])
				return
			}
			globalCtx.Renderer.Render(val, nil)
		},
	}

	configSetCmd = &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set configuration value",
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			err := globalCtx.Config.Set(args[0], args[1])
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			err = globalCtx.Config.Save()
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Config key '%s' set successfully to '%s'.\n", args[0], args[1])
		},
	}

	configListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all configuration keys and values",
		Run: func(cmd *cobra.Command, args []string) {
			// Print standard profile details
			profiles := globalCtx.Config.Get("profiles")
			globalCtx.Renderer.Render(profiles, nil)
		},
	}
)

func init() {
	configCmd.AddCommand(configGetCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configListCmd)
	rootCmd.AddCommand(configCmd)
}
