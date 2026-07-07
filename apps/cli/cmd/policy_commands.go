package cmd

import (
	"github.com/spf13/cobra"
)

var (
	policyCmd = &cobra.Command{
		Use:   "policy",
		Short: "Manage and audit organizational intelligence compliance policies",
	}

	policyListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all active, published compliance policies",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Fetching policies...")
			resp, err := globalCtx.Client.Get("/governance/policies", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			globalCtx.Renderer.Render(resp, nil)
		},
	}
)

func init() {
	policyCmd.AddCommand(policyListCmd)

	// Register stubs for remaining lifecycles
	policyCmd.AddCommand(createStubCommand("show <name>", "Show details of a compliance policy"))
	policyCmd.AddCommand(createStubCommand("enable <name>", "Enable compliance rules enforcement"))
	policyCmd.AddCommand(createStubCommand("disable <name>", "Disable rules enforcement"))
	policyCmd.AddCommand(createStubCommand("simulate <args>", "Simulate payload evaluations dry-run"))
	policyCmd.AddCommand(createStubCommand("violations", "List occurred security incidents"))
	policyCmd.AddCommand(createStubCommand("audits", "Fetch transaction logs details"))
	policyCmd.AddCommand(createStubCommand("packs", "List predefined compliance packs"))
	policyCmd.AddCommand(createStubCommand("metrics", "Expose hit rate and average latency metrics"))
	policyCmd.AddCommand(createStubCommand("explain <id>", "Explain PDP decision reasoning rules"))

	rootCmd.AddCommand(policyCmd)
}
