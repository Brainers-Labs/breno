package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Version metadata, overridable at build time:
//   go build -ldflags "-X company-brain/cli/cmd.Version=1.0.0 -X company-brain/cli/cmd.GitCommit=<sha> -X company-brain/cli/cmd.BuildTime=<date>"
var (
	Version   = "2.0.0-beta1"
	GitCommit = "unknown"
	BuildTime = "unknown"

	versionCmd = &cobra.Command{
		Use:   "version",
		Short: "Display version details of the Breno CLI",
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

			fmt.Fprintf(cmd.OutOrStdout(), "Breno CLI %s (Commit: %s, Built: %s)\n", Version, GitCommit, BuildTime)
		},
	}
)

func init() {
	rootCmd.AddCommand(versionCmd)
}
