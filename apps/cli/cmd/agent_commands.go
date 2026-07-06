package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

type agentRow struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type agentRows []agentRow

func (ar agentRows) Headers() []string {
	return []string{"Agent Name", "Role"}
}

func (ar agentRows) Rows() [][]string {
	var rows [][]string
	for _, r := range ar {
		rows = append(rows, []string{r.Name, r.Role})
	}
	return rows
}

type taskRow struct {
	ID         string  `json:"id"`
	AgentName  string  `json:"agent_name"`
	Status     string  `json:"status"`
	Goal       string  `json:"goal"`
	DurationMS int     `json:"duration_ms"`
	Cost       float64 `json:"cost"`
}

type taskRows []taskRow

func (tr taskRows) Headers() []string {
	return []string{"Task ID", "Agent Name", "Status", "Goal", "Duration (ms)", "Cost ($)"}
}

func (tr taskRows) Rows() [][]string {
	var rows [][]string
	for _, r := range tr {
		rows = append(rows, []string{
			r.ID, r.AgentName, r.Status, r.Goal,
			fmt.Sprintf("%d", r.DurationMS),
			fmt.Sprintf("%.4f", r.Cost),
		})
	}
	return rows
}

var (
	agentsCmd = &cobra.Command{
		Use:   "agents",
		Short: "Manage and run autonomous system agents",
	}

	agentsListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all registered autonomous agents",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running agents list command")
			respBytes, err := globalCtx.Client.Get("/agents", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					Name string `json:"name"`
					Role string `json:"role"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode agents: %w", errUnmarshal))
				return
			}

			var rows agentRows
			for _, a := range result.Data {
				rows = append(rows, agentRow{Name: a.Name, Role: a.Role})
			}
			globalCtx.Renderer.Render(rows, nil)
		},
	}

	agentsRunCmd = &cobra.Command{
		Use:   "run <agent-name> <goal-text>",
		Short: "Trigger a task execution on a specific agent",
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running agents run command")
			agentName := args[0]
			goal := args[1]

			payload := map[string]interface{}{
				"agent_name": agentName,
				"goal":       goal,
				"inputs":     json.RawMessage("{}"),
			}

			respBytes, err := globalCtx.Client.Post("/agents/tasks", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					ID        string `json:"id"`
					AgentName string `json:"agent_name"`
					Status    string `json:"status"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to parse task response: %w", errUnmarshal))
				return
			}

			fmt.Printf("Task submitted successfully to '%s'!\n", result.Data.AgentName)
			fmt.Printf("Task ID: %s\n", result.Data.ID)
			fmt.Printf("Status: %s (Check status with 'brainers agents task %s')\n", result.Data.Status, result.Data.ID)
		},
	}

	agentsTaskCmd = &cobra.Command{
		Use:   "task <task-id>",
		Short: "Query execution details and status of an agent task",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running agents task command")
			idStr := args[0]
			if _, errUUID := uuid.Parse(idStr); errUUID != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("invalid task UUID format: %s", idStr))
				return
			}

			respBytes, err := globalCtx.Client.Get("/agents/tasks/"+idStr, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					ID         string          `json:"id"`
					AgentName  string          `json:"agent_name"`
					Status     string          `json:"status"`
					Goal       string          `json:"goal"`
					Outputs    json.RawMessage `json:"outputs"`
					ErrorMsg   string          `json:"error_msg"`
					DurationMS int             `json:"duration_ms"`
					Cost       float64         `json:"cost"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to parse task: %w", errUnmarshal))
				return
			}

			rows := taskRows{
				{
					ID:         result.Data.ID,
					AgentName:  result.Data.AgentName,
					Status:     result.Data.Status,
					Goal:       result.Data.Goal,
					DurationMS: result.Data.DurationMS,
					Cost:       result.Data.Cost,
				},
			}
			globalCtx.Renderer.Render(rows, nil)

			if result.Data.Status == "Succeeded" {
				fmt.Println("\nOutputs:")
				fmt.Println(string(result.Data.Outputs))
			} else if result.Data.Status == "Failed" {
				fmt.Printf("\nError: %s\n", result.Data.ErrorMsg)
			}
		},
	}
)

func init() {
	agentsCmd.AddCommand(agentsListCmd)
	agentsCmd.AddCommand(agentsRunCmd)
	agentsCmd.AddCommand(agentsTaskCmd)
	rootCmd.AddCommand(agentsCmd)
}
