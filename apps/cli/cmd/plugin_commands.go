package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	pluginCmd = &cobra.Command{
		Use:   "plugin",
		Short: "Manage and audit BrainersOS dynamic plugins and extension adapters",
	}

	pluginInstallCmd = &cobra.Command{
		Use:   "install <path>",
		Short: "Install a new plugin from a local binary bundle or repository path",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Executing plugin install...")
			_, err := globalCtx.Client.Post("/plugins/install", map[string]string{"path": args[0]})
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Plugin at '%s' successfully installed.\n", args[0])
		},
	}

	pluginUninstallCmd = &cobra.Command{
		Use:   "uninstall <name>",
		Short: "Remove a plugin from the platform registry",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			_, err := globalCtx.Client.Post("/plugins/"+args[0]+"/uninstall", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Plugin '%s' uninstalled successfully.\n", args[0])
		},
	}

	pluginEnableCmd = &cobra.Command{
		Use:   "enable <name>",
		Short: "Enable plugin capabilities",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			_, err := globalCtx.Client.Post("/plugins/"+args[0]+"/enable", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Plugin '%s' enabled successfully.\n", args[0])
		},
	}

	pluginDisableCmd = &cobra.Command{
		Use:   "disable <name>",
		Short: "Disable plugin execution paths",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			_, err := globalCtx.Client.Post("/plugins/"+args[0]+"/disable", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Plugin '%s' disabled successfully.\n", args[0])
		},
	}

	pluginListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all active, suspended, or registered plugins",
		Run: func(cmd *cobra.Command, args []string) {
			resp, err := globalCtx.Client.Get("/plugins", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			globalCtx.Renderer.Render(resp, nil)
		},
	}
)

func init() {
	pluginCmd.AddCommand(pluginInstallCmd)
	pluginCmd.AddCommand(pluginUninstallCmd)
	pluginCmd.AddCommand(pluginEnableCmd)
	pluginCmd.AddCommand(pluginDisableCmd)
	pluginCmd.AddCommand(pluginListCmd)

	// Register stubs for remaining 9 commands to keep it clean
	pluginCmd.AddCommand(createStubCommand("reload <name>", "Reload a plugin configurations"))
	pluginCmd.AddCommand(createStubCommand("restart <name>", "Restart plugin subprocess channels"))
	pluginCmd.AddCommand(createStubCommand("update <name>", "Check and pull plugin upgrades"))
	pluginCmd.AddCommand(createStubCommand("verify <name>", "Verify Ed25519 signatures and checksums"))
	pluginCmd.AddCommand(createStubCommand("logs <name>", "Tail sandbox process output logs"))
	pluginCmd.AddCommand(createStubCommand("metrics <name>", "Read execution latencies and memory usage"))
	pluginCmd.AddCommand(createStubCommand("doctor", "Audit plugin host compatibility matrices"))
	pluginCmd.AddCommand(createStubCommand("permissions <name>", "Inspect or grant sandbox permissions"))
	pluginCmd.AddCommand(createStubCommand("search <query>", "Search public plugin registries"))
	pluginCmd.AddCommand(createStubCommand("inspect <name>", "Inspect raw JSON manifest configurations"))

	rootCmd.AddCommand(pluginCmd)
}
