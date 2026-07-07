package cmd

import (
	"fmt"

	"company-brain/cli/internal/shell"
	"github.com/spf13/cobra"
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

// previewFlag reveals not-yet-implemented (preview) commands in help output.
var previewFlag bool

// previewCommands are registered but hidden from the default command tree so
// `--help` shows only working commands (H4.6). Pass --preview to reveal them.
var previewCommands []*cobra.Command

// createStubCommand builds a preview command that announces it is not yet
// active. It is hidden by default and tracked for --preview revelation.
func createStubCommand(use, short string) *cobra.Command {
	c := &cobra.Command{
		Use:    use,
		Short:  "[preview] " + short,
		Hidden: true,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("Command '%s' is a preview capability and is not yet active.\n", cmd.Name())
		},
	}
	previewCommands = append(previewCommands, c)
	return c
}

// revealPreviewIfRequested un-hides preview commands when --preview is set.
// Registered with cobra.OnInitialize so it runs after flag parsing.
func revealPreviewIfRequested() {
	if !previewFlag {
		return
	}
	for _, c := range previewCommands {
		c.Hidden = false
	}
}

func init() {
	rootCmd.AddCommand(shellCmd)
	rootCmd.PersistentFlags().BoolVar(&previewFlag, "preview", false, "show preview (not-yet-implemented) commands")
	cobra.OnInitialize(revealPreviewIfRequested)

	// Direct Core Commands
	rootCmd.AddCommand(createStubCommand("ask <question>", "Query the Enterprise Intelligence RAG engine"))
	rootCmd.AddCommand(createStubCommand("analyze", "Execute centrality and surprise analysis on knowledge graph"))
	rootCmd.AddCommand(createStubCommand("ingest <path|url>", "Ingest local directories, files, or URLs"))
	rootCmd.AddCommand(createStubCommand("sync", "Manually trigger all configured connectors"))
	rootCmd.AddCommand(createStubCommand("learn", "Trigger organizational reflection and time-decay learning digest"))
	rootCmd.AddCommand(createStubCommand("watch", "Watch file systems/directories for changes to auto-ingest"))
	rootCmd.AddCommand(createStubCommand("benchmark", "Run performance profiling benchmarks"))
	rootCmd.AddCommand(createStubCommand("update", "Check, download, and install CLI tool updates"))

	// Connector Subcommands
	connectorCmd := &cobra.Command{Use: "connector", Short: "[preview] Configure and inspect enterprise software connectors", Hidden: true}
	previewCommands = append(previewCommands, connectorCmd)
	connectorCmd.AddCommand(createStubCommand("list", "List configured data connectors"))
	connectorCmd.AddCommand(createStubCommand("add <provider>", "Configure and add a new connector"))
	connectorCmd.AddCommand(createStubCommand("sync <id>", "Sync data from a specific connector"))
	connectorCmd.AddCommand(createStubCommand("logs <id>", "Fetch synchronization logs"))
	connectorCmd.AddCommand(createStubCommand("health <id>", "Verify connection health of connector provider"))
	rootCmd.AddCommand(connectorCmd)

	// Report Subcommands
	reportCmd := &cobra.Command{Use: "report", Short: "[preview] Synthesize scheduled intelligence reports", Hidden: true}
	previewCommands = append(previewCommands, reportCmd)
	reportCmd.AddCommand(createStubCommand("daily", "Generate daily digest of organization changes"))
	reportCmd.AddCommand(createStubCommand("weekly", "Generate weekly summary department updates"))
	reportCmd.AddCommand(createStubCommand("executive", "Generate executive RAG-narrative summary report"))
	rootCmd.AddCommand(reportCmd)

	// G2 Amendment 17: Additional OS command stubs
	rootCmd.AddCommand(createStubCommand("workflow", "Manage or trigger event-driven automated workflows"))
	rootCmd.AddCommand(createStubCommand("extension", "List or manage custom frontend visualization widgets"))
	rootCmd.AddCommand(createStubCommand("monitor", "Monitor system metrics and workspace load factors"))
	rootCmd.AddCommand(createStubCommand("logs", "Tail system logs or tail connector runtime execution outputs"))
	rootCmd.AddCommand(createStubCommand("trace", "View distributed Jaeger/OpenTelemetry spans for RAG queries"))
	rootCmd.AddCommand(createStubCommand("inspect", "Inspect internal agent runtime state"))
	rootCmd.AddCommand(createStubCommand("events", "Tail the internal system Event Bus stream"))

	// G2 Amendment 15: Workspace command support stub
	rootCmd.AddCommand(createStubCommand("workspace <set|get|list>", "Switch and manage remote organization workspaces"))
}
