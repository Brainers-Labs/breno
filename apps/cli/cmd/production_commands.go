package cmd

import (
	"github.com/spf13/cobra"
)

var (
	productionCmd = &cobra.Command{
		Use:   "production",
		Short: "Perform production diagnostics and audit readiness checks",
	}

	productionDoctorCmd = &cobra.Command{
		Use:   "doctor",
		Short: "Run the server's deep health check (databases, Neo4j, GDS)",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running health deep check...")
			resp, err := globalCtx.Client.Get("/health/deep", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			globalCtx.Renderer.Render(resp, nil)
		},
	}
)

func init() {
	productionCmd.AddCommand(productionDoctorCmd)

	// Stub remaining operations
	productionCmd.AddCommand(createStubCommand("simulate-failover", "Simulate master DB failover to read replica"))
	productionCmd.AddCommand(createStubCommand("backup-verify", "Trigger automated restore validation test runs"))
	productionCmd.AddCommand(createStubCommand("chaos", "Inject controlled network packet drops inside namespaces"))

	rootCmd.AddCommand(productionCmd)
}
