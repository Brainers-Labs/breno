package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

type runRow struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	VersionID string `json:"version_id"`
	Date      string `json:"created_at"`
}

type runRows []runRow

func (rr runRows) Headers() []string {
	return []string{"Run ID", "Status", "Version ID", "Created At"}
}

func (rr runRows) Rows() [][]string {
	var rows [][]string
	for _, r := range rr {
		rows = append(rows, []string{r.ID, r.Status, r.VersionID, r.Date})
	}
	return rows
}

type wStepRow struct {
	ID         string  `json:"id"`
	NodeID     string  `json:"node_id"`
	AgentName  string  `json:"agent_name"`
	Goal       string  `json:"goal"`
	Status     string  `json:"status"`
	DurationMS int     `json:"duration_ms"`
	Cost       float64 `json:"cost"`
}

type wStepRows []wStepRow

func (ws wStepRows) Headers() []string {
	return []string{"Step ID", "Node ID", "Agent", "Goal", "Status", "Duration (ms)", "Cost ($)"}
}

func (ws wStepRows) Rows() [][]string {
	var rows [][]string
	for _, r := range ws {
		rows = append(rows, []string{
			r.ID, r.NodeID, r.AgentName, r.Goal, r.Status,
			fmt.Sprintf("%d", r.DurationMS),
			fmt.Sprintf("%.4f", r.Cost),
		})
	}
	return rows
}

var (
	workflowsCmd = &cobra.Command{
		Use:   "workflows",
		Short: "Orchestrate, trace, and monitor versioned system execution workflows",
	}

	workflowsListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all active or historical workflow runs",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows list command")
			respBytes, err := globalCtx.Client.Get("/agents/workflows/runs", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID                string `json:"id"`
					Status            string `json:"status"`
					WorkflowVersionID string `json:"workflow_version_id"`
					CreatedAt         string `json:"created_at"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode runs: %w", errUnmarshal))
				return
			}

			var rows runRows
			for _, r := range result.Data {
				rows = append(rows, runRow{
					ID:        r.ID,
					Status:    r.Status,
					VersionID: r.WorkflowVersionID,
					Date:      r.CreatedAt,
				})
			}
			globalCtx.Renderer.Render(rows, nil)
		},
	}

	workflowsShowCmd = &cobra.Command{
		Use:   "show <run-id>",
		Short: "Display step execution DAG statuses of a workflow run",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows show command")
			idStr := args[0]
			if _, errUUID := uuid.Parse(idStr); errUUID != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("invalid run UUID: %w", errUUID))
				return
			}

			respBytes, err := globalCtx.Client.Get("/agents/workflows/runs/"+idStr+"/steps", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID         string  `json:"id"`
					NodeID     string  `json:"node_id"`
					AgentName  string  `json:"agent_name"`
					Goal       string  `json:"goal"`
					Status     string  `json:"status"`
					DurationMS int     `json:"duration_ms"`
					Cost       float64 `json:"cost"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode steps: %w", errUnmarshal))
				return
			}

			var rows wStepRows
			for _, s := range result.Data {
				rows = append(rows, wStepRow{
					ID:         s.ID,
					NodeID:     s.NodeID,
					AgentName:  s.AgentName,
					Goal:       s.Goal,
					Status:     s.Status,
					DurationMS: s.DurationMS,
					Cost:       s.Cost,
				})
			}
			globalCtx.Renderer.Render(rows, nil)
		},
	}

	workflowsApproveCmd = &cobra.Command{
		Use:   "approve <step-id>",
		Short: "Approve a suspended human approval gate step",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows approve command")
			stepIDStr := args[0]
			if _, errUUID := uuid.Parse(stepIDStr); errUUID != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("invalid step UUID: %w", errUUID))
				return
			}

			respBytes, err := globalCtx.Client.Post("/agents/workflows/steps/"+stepIDStr+"/approve", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			fmt.Println("Step approved successfully!")
			fmt.Println(string(respBytes))
		},
	}

	workflowsCancelCmd = &cobra.Command{
		Use:   "cancel <run-id>",
		Short: "Terminate execution of a running workflow",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows cancel command")
			runIDStr := args[0]
			_, err := globalCtx.Client.Post("/agents/workflows/runs/"+runIDStr+"/cancel", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Workflow run %s cancelled successfully.\n", runIDStr)
		},
	}

	workflowsRetryCmd = &cobra.Command{
		Use:   "retry <run-id>",
		Short: "Retry a failed workflow run from the point of failure",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows retry command")
			runIDStr := args[0]
			_, err := globalCtx.Client.Post("/agents/workflows/runs/"+runIDStr+"/retry", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Printf("Workflow run %s resumed successfully.\n", runIDStr)
		},
	}

	workflowsGraphCmd = &cobra.Command{
		Use:   "graph <run-id>",
		Short: "Render an ASCII DAG layout of the workflow steps",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows graph command")
			idStr := args[0]
			respBytes, err := globalCtx.Client.Get("/agents/workflows/runs/"+idStr+"/steps", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					NodeID    string   `json:"node_id"`
					Status    string   `json:"status"`
					DependsOn []string `json:"depends_on"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("=== Workflow Execution DAG Graph ===")
			for _, s := range result.Data {
				fmt.Printf("[%s] Status: %s\n", s.NodeID, s.Status)
				if len(s.DependsOn) > 0 {
					fmt.Printf("   └── Depends on: %v\n", s.DependsOn)
				}
			}
		},
	}

	workflowsTraceCmd = &cobra.Command{
		Use:   "trace <run-id>",
		Short: "Display run variables and execution trace context parameters",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows trace command")
			idStr := args[0]
			respBytes, err := globalCtx.Client.Get("/agents/workflows/runs/"+idStr, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					Context         json.RawMessage `json:"context"`
					TriggerSource   json.RawMessage `json:"trigger_source"`
					DelegationGraph json.RawMessage `json:"delegation_graph"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("Shared Context Variables:")
			fmt.Println(string(result.Data.Context))
			fmt.Println("\nTrigger Provenance:")
			fmt.Println(string(result.Data.TriggerSource))
			fmt.Println("\nDelegation Trace Graph:")
			fmt.Println(string(result.Data.DelegationGraph))
		},
	}

	workflowsTimelineCmd = &cobra.Command{
		Use:   "timeline <run-id>",
		Short: "Display the chronological step status transition evolution timeline",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows timeline command")
			idStr := args[0]
			respBytes, err := globalCtx.Client.Get("/agents/workflows/runs/"+idStr+"/steps", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					NodeID    string `json:"node_id"`
					Status    string `json:"status"`
					UpdatedAt string `json:"updated_at"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("Chronological Execution Steps Status Evolution:")
			for _, s := range result.Data {
				fmt.Printf("[%s] Step '%s' transitioned to state: %s\n", s.UpdatedAt, s.NodeID, s.Status)
			}
		},
	}

	workflowsExportCmd = &cobra.Command{
		Use:   "export <run-id>",
		Short: "Export full workflow run structures as JSON",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running workflows export command")
			idStr := args[0]
			respBytes, err := globalCtx.Client.Get("/agents/workflows/runs/"+idStr, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Println(string(respBytes))
		},
	}
)

func init() {
	workflowsCmd.AddCommand(workflowsListCmd)
	workflowsCmd.AddCommand(workflowsShowCmd)
	workflowsCmd.AddCommand(workflowsApproveCmd)
	workflowsCmd.AddCommand(workflowsCancelCmd)
	workflowsCmd.AddCommand(workflowsRetryCmd)
	workflowsCmd.AddCommand(workflowsGraphCmd)
	workflowsCmd.AddCommand(workflowsTraceCmd)
	workflowsCmd.AddCommand(workflowsTimelineCmd)
	workflowsCmd.AddCommand(workflowsExportCmd)
	rootCmd.AddCommand(workflowsCmd)
}
