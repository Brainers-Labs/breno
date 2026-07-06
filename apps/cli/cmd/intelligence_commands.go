package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

type goalRow struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Priority  string `json:"priority"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

type goalRows []goalRow

func (gr goalRows) Headers() []string {
	return []string{"Goal ID", "Title", "Priority", "Status", "Created At"}
}

func (gr goalRows) Rows() [][]string {
	var rows [][]string
	for _, g := range gr {
		rows = append(rows, []string{g.ID, g.Title, g.Priority, g.Status, g.CreatedAt})
	}
	return rows
}

type g6DecisionRow struct {
	ID             string `json:"id"`
	ChosenStrategy string `json:"chosen_strategy"`
	Problem        string `json:"problem_statement"`
	CreatedAt      string `json:"created_at"`
}

type g6DecisionRows []g6DecisionRow

func (dr g6DecisionRows) Headers() []string {
	return []string{"Decision ID", "Chosen Strategy", "Problem Statement", "Created At"}
}

func (dr g6DecisionRows) Rows() [][]string {
	var rows [][]string
	for _, d := range dr {
		rows = append(rows, []string{d.ID, d.ChosenStrategy, d.Problem, d.CreatedAt})
	}
	return rows
}

var (
	goalsCmd = &cobra.Command{
		Use:   "goals",
		Short: "Manage and trace high-level system execution Goals",
	}

	goalsListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all tracked system goals",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running goals list command")
			respBytes, err := globalCtx.Client.Get("/agents/intelligence/goals", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []goalRow `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode goals: %w", errUnmarshal))
				return
			}

			globalCtx.Renderer.Render(goalRows(result.Data), nil)
		},
	}

	reasonCmd = &cobra.Command{
		Use:   "reason <goal-title>",
		Short: "Submit a new goal and trigger deliberative reasoning strategy selection",
		Args:  cobra.MinimumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running reason command")
			goalTitle := args[0]

			reqBody, _ := json.Marshal(map[string]interface{}{
				"title":          goalTitle,
				"priority":       "High",
				"business_value": 1.0,
			})

			respBytes, err := globalCtx.Client.Post("/agents/intelligence/goals", bytes.NewReader(reqBody))
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data goalRow `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode goal creation: %w", errUnmarshal))
				return
			}

			fmt.Println("Goal created and reasoning triggered successfully!")
			fmt.Printf("Goal ID: %s\n", result.Data.ID)
			fmt.Printf("Status: %s\n", result.Data.Status)
		},
	}

	thinkCmd = &cobra.Command{
		Use:   "think <goal-id>",
		Short: "Trace observations, assumptions, and hypotheses reasoning chain",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running think command")
			goalID := args[0]

			// Retrieve the decision of this goal
			respBytes, err := globalCtx.Client.Get("/agents/intelligence/decisions", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID             string          `json:"id"`
					GoalID         *string         `json:"goal_id"`
					ReasoningChain json.RawMessage `json:"reasoning_chain"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			for _, d := range result.Data {
				if d.GoalID != nil && *d.GoalID == goalID {
					fmt.Println("=== Deliberative Reasoning Chain ===")
					fmt.Println(string(d.ReasoningChain))
					return
				}
			}
			fmt.Println("No decision records found for this goal.")
		},
	}

	planCmd = &cobra.Command{
		Use:   "plan <plan-id>",
		Short: "Display planning graph details including version, milestones, and critical path",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running plan command")
			planID := args[0]

			respBytes, err := globalCtx.Client.Get("/agents/intelligence/plans/"+planID, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					ID          string          `json:"id"`
					Version     int             `json:"version"`
					PlanGraph   json.RawMessage `json:"plan_graph"`
					Objectives  json.RawMessage `json:"objectives"`
					Assumptions json.RawMessage `json:"assumptions"`
					Risks       json.RawMessage `json:"risks"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to decode plan: %w", errUnmarshal))
				return
			}

			fmt.Printf("Plan ID: %s (Version: %d)\n", result.Data.ID, result.Data.Version)
			fmt.Println("\nPlan Graph Structural Layout:")
			fmt.Println(string(result.Data.PlanGraph))
			fmt.Println("\nObjectives:")
			fmt.Println(string(result.Data.Objectives))
			fmt.Println("\nAssumptions:")
			fmt.Println(string(result.Data.Assumptions))
			fmt.Println("\nRisks:")
			fmt.Println(string(result.Data.Risks))
		},
	}

	evaluateCmd = &cobra.Command{
		Use:   "evaluate <decision-id>",
		Short: "Displays cost function weighting calculations for a decision",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running evaluate command")
			decID := args[0]

			respBytes, err := globalCtx.Client.Get("/agents/intelligence/decisions/"+decID, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					CostFunction json.RawMessage `json:"cost_function"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("=== Cost Function Weighting Calculations ===")
			fmt.Println(string(result.Data.CostFunction))
		},
	}

	compareCmd = &cobra.Command{
		Use:   "compare <decision-id>",
		Short: "Compare strategy alternatives and score metrics",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running compare command")
			decID := args[0]

			respBytes, err := globalCtx.Client.Get("/agents/intelligence/decisions/"+decID, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					AlternativesGraph json.RawMessage `json:"alternatives_graph"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("=== Strategy Alternatives Comparison Matrix ===")
			fmt.Println(string(result.Data.AlternativesGraph))
		},
	}

	reflectCmd = &cobra.Command{
		Use:   "reflect <run-id>",
		Short: "Display timelines, accuracies, and organizational knowledge reflections",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running reflect command")
			runID := args[0]

			respBytes, err := globalCtx.Client.Get("/agents/intelligence/reflections/"+runID, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID                     string          `json:"id"`
					TimelineStage          string          `json:"timeline_stage"`
					PredictionAccuracy     float64         `json:"prediction_accuracy"`
					ExecutionAccuracy      float64         `json:"execution_accuracy"`
					GroundingScore         float64         `json:"grounding_score"`
					CounterfactualAnalysis json.RawMessage `json:"counterfactual_analysis"`
					OrgKnowledge           json.RawMessage `json:"organizational_knowledge"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("=== Post-Execution Self Reflections Timeline ===")
			for _, ref := range result.Data {
				fmt.Printf("\n[Reflection ID: %s] Stage: %s\n", ref.ID, ref.TimelineStage)
				fmt.Printf("  - Prediction Accuracy: %.2f\n", ref.PredictionAccuracy)
				fmt.Printf("  - Execution Accuracy:  %.2f\n", ref.ExecutionAccuracy)
				fmt.Printf("  - Grounding Score:     %.2f\n", ref.GroundingScore)
				fmt.Println("  - Counterfactual Analysis:")
				fmt.Println("    " + string(ref.CounterfactualAnalysis))
				fmt.Println("  - Generated Best Practices / Anti-patterns:")
				fmt.Println("    " + string(ref.OrgKnowledge))
			}
		},
	}

	g6ExplainCmd = &cobra.Command{
		Use:   "explain <plan-id>",
		Short: "Show planning graph explainability notes ('Why' statements)",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running explain command")
			planID := args[0]

			respBytes, err := globalCtx.Client.Get("/agents/intelligence/plans/"+planID, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					ExplainabilityNotes json.RawMessage `json:"explainability_notes"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Println("=== Planning Graph Explainability Notes ===")
			fmt.Println(string(result.Data.ExplainabilityNotes))
		},
	}
)

func init() {
	goalsCmd.AddCommand(goalsListCmd)
	rootCmd.AddCommand(goalsCmd)

	rootCmd.AddCommand(reasonCmd)
	rootCmd.AddCommand(thinkCmd)
	rootCmd.AddCommand(planCmd)
	rootCmd.AddCommand(evaluateCmd)
	rootCmd.AddCommand(compareCmd)
	rootCmd.AddCommand(reflectCmd)
	rootCmd.AddCommand(g6ExplainCmd)
}
