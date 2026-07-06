package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"company-brain/cli/internal/shell"
)

var shellCmd = &cobra.Command{
	Use:   "shell",
	Short: "Start an interactive developer shell",
	Run: func(cmd *cobra.Command, args []string) {
		globalCtx.Logger.Println("Launching interactive shell")
		s := shell.NewShell(rootCmd, globalCtx.Stdin, globalCtx.Stdout, globalCtx.Stderr)
		if err := s.Run(); err != nil {
			globalCtx.Renderer.Render(nil, fmt.Errorf("shell exited with error: %w", err))
		}
	},
}

// Stubs for future intelligence platform phases
func createStubCommand(use, short string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: "[G-OS Roadmap] " + short,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("Command '%s' is registered. This capability will be activated in a subsequent G-phase.\n", cmd.Name())
		},
	}
}

func init() {
	rootCmd.AddCommand(shellCmd)

	// Direct Core Commands
	rootCmd.AddCommand(createStubCommand("ask <question>", "Query the Enterprise Intelligence RAG engine"))
	rootCmd.AddCommand(createStubCommand("analyze", "Execute centrality and surprise analysis on knowledge graph"))
	rootCmd.AddCommand(createStubCommand("ingest <path|url>", "Ingest local directories, files, or URLs"))
	rootCmd.AddCommand(createStubCommand("sync", "Manually trigger all configured connectors"))
	rootCmd.AddCommand(createStubCommand("learn", "Trigger organizational reflection and time-decay learning digest"))
	rootCmd.AddCommand(createStubCommand("watch", "Watch file systems/directories for changes to auto-ingest"))
	rootCmd.AddCommand(createStubCommand("serve", "Start the BrainersOS Model Context Protocol (MCP) server"))
	rootCmd.AddCommand(createStubCommand("benchmark", "Run performance profiling benchmarks"))
	rootCmd.AddCommand(createStubCommand("update", "Check, download, and install CLI tool updates"))

	// Graph Subcommands
	graphCmd := &cobra.Command{Use: "graph", Short: "Explore, export, and check impact paths on Knowledge Graph"}
	graphCmd.AddCommand(createStubCommand("show", "Render visual or text layout of subgraphs"))
	graphCmd.AddCommand(createStubCommand("search <query>", "Search graph entities and attributes"))
	graphCmd.AddCommand(createStubCommand("explain <entity-id>", "Explain entity connections and evidence source"))
	graphCmd.AddCommand(createStubCommand("export <format>", "Export graph structure (JSON/GraphML/Mermaid)"))
	graphCmd.AddCommand(createStubCommand("timeline", "Display temporal evolution of graph entities"))
	graphCmd.AddCommand(createStubCommand("impact <entity-id>", "Compute BFS ripple effect impact analysis"))
	graphCmd.AddCommand(createStubCommand("evolve", "Check evolution paths of policies or decisions over time"))
	rootCmd.AddCommand(graphCmd)

	// Connector Subcommands
	connectorCmd := &cobra.Command{Use: "connector", Short: "Configure and inspect enterprise software connectors"}
	connectorCmd.AddCommand(createStubCommand("list", "List configured data connectors"))
	connectorCmd.AddCommand(createStubCommand("add <provider>", "Configure and add a new connector"))
	connectorCmd.AddCommand(createStubCommand("sync <id>", "Sync data from a specific connector"))
	connectorCmd.AddCommand(createStubCommand("logs <id>", "Fetch synchronization logs"))
	connectorCmd.AddCommand(createStubCommand("health <id>", "Verify connection health of connector provider"))
	rootCmd.AddCommand(connectorCmd)

	// Report Subcommands
	reportCmd := &cobra.Command{Use: "report", Short: "Synthesize scheduled intelligence reports"}
	reportCmd.AddCommand(createStubCommand("daily", "Generate daily digest of organization changes"))
	reportCmd.AddCommand(createStubCommand("weekly", "Generate weekly summary department updates"))
	reportCmd.AddCommand(createStubCommand("executive", "Generate executive RAG-narrative summary report"))
	rootCmd.AddCommand(reportCmd)

	// G2 Amendment 17: Additional OS command stubs
	rootCmd.AddCommand(createStubCommand("memory", "Inspect or search organizational working/long-term memory stores"))
	rootCmd.AddCommand(createStubCommand("workflow", "Manage or trigger event-driven automated workflows"))
	rootCmd.AddCommand(createStubCommand("policy", "Configure and inspect the Intelligence Policy Engine rules"))
	rootCmd.AddCommand(createStubCommand("plugin", "Install or manage developer extensions and prompt packs"))
	rootCmd.AddCommand(createStubCommand("extension", "List or manage custom frontend visualization widgets"))
	rootCmd.AddCommand(createStubCommand("monitor", "Monitor system metrics and workspace load factors"))
	rootCmd.AddCommand(createStubCommand("logs", "Tail system logs or tail connector runtime execution outputs"))
	rootCmd.AddCommand(createStubCommand("trace", "View distributed Jaeger/OpenTelemetry spans for RAG queries"))
	rootCmd.AddCommand(createStubCommand("inspect", "Inspect internal agent runtime state"))
	rootCmd.AddCommand(createStubCommand("events", "Tail the internal system Event Bus stream"))

	// G2 Amendment 15: Workspace command support stub
	rootCmd.AddCommand(createStubCommand("workspace <set|get|list>", "Switch and manage remote organization workspaces"))
}
