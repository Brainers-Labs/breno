package cmd

import (
	"fmt"

	"company-brain/cli/internal/doctor"
	"company-brain/cli/internal/renderer"
	"github.com/spf13/cobra"
)

type diagnosticRows []doctor.DiagnosticResult

func (d diagnosticRows) Headers() []string {
	return []string{"Diagnostic Check", "Status", "Details"}
}

func (d diagnosticRows) Rows() [][]string {
	var rows [][]string
	for _, item := range d {
		statusStr := "PASSED"
		if !item.Passed {
			statusStr = "FAILED"
		}
		rows = append(rows, []string{item.Name, statusStr, item.Message})
	}
	return rows
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Run diagnostics on the platform and database prerequisites",
	Run: func(cmd *cobra.Command, args []string) {
		globalCtx.Logger.Println("Running doctor command")

		tr := renderer.NewTerminalRenderer(globalCtx.Stdout)

		// Check if we are running in interactive/pretty output mode
		outputVal := globalCtx.Config.Get("profiles." + globalCtx.ProfileName + ".output")
		if outputFlag != "" {
			outputVal = outputFlag
		}

		isPretty := outputVal == "table" || outputVal == "pretty" || outputVal == ""

		if isPretty {
			tr.Heading("Running Platform Diagnostics")
		}

		// Run diagnostics
		results := doctor.RunDiagnostics(globalCtx, tr)

		if isPretty {
			allPassed := true
			for _, r := range results {
				if r.Passed {
					tr.Success(fmt.Sprintf("%s: %s", r.Name, r.Message))
				} else {
					tr.Error(fmt.Sprintf("%s: %s", r.Name, r.Message))
					allPassed = false
				}
			}

			fmt.Println()
			if allPassed {
				tr.Success("All diagnostic checks passed. System is ready to proceed.")
			} else {
				tr.Warning("Some checks failed or degraded. Review configuration or DB logs.")
			}
		} else {
			// Structured output
			globalCtx.Renderer.Render(diagnosticRows(results), nil)
		}
	},
}

func init() {
	rootCmd.AddCommand(doctorCmd)
}
