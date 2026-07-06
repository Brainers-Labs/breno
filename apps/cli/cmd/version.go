package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	Version   = "2.0.0-beta1"
	GitCommit = "unknown"
	BuildTime = "unknown"

	versionCmd = &cobra.Command{
		Use:   "version",
		Short: "Display version details of Brainers CLI",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running version command")

			outputVal := globalCtx.Config.Get("profiles." + globalCtx.ProfileName + ".output")
			if outputFlag != "" {
				outputVal = outputFlag
			}

			if outputVal == "json" {
				payload := map[string]string{
					"version":    Version,
					"git_commit": GitCommit,
					"build_time": BuildTime,
				}
				globalCtx.Renderer.Render(payload, nil)
				return
			}

			fmt.Fprintf(cmd.OutOrStdout(), "BrainersOS CLI %s (Commit: %s, Built: %s)\n", Version, GitCommit, BuildTime)
		},
	}
)

func init() {
	rootCmd.AddCommand(versionCmd)
}
