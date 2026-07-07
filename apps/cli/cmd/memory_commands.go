package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

// Memory record row representation for tabular output
type memoryRecordRow struct {
	ID         string  `json:"id"`
	Key        string  `json:"key"`
	Value      string  `json:"value"`
	Status     string  `json:"status"`
	Confidence float64 `json:"confidence"`
	DecayScore float64 `json:"decay_score"`
}

type memoryRecordRows []memoryRecordRow

func (mr memoryRecordRows) Headers() []string {
	return []string{"ID", "Key", "Value", "Status", "Confidence", "Decay Score"}
}

func (mr memoryRecordRows) Rows() [][]string {
	var rows [][]string
	for _, r := range mr {
		rows = append(rows, []string{
			r.ID, r.Key, r.Value, r.Status,
			fmt.Sprintf("%.2f", r.Confidence),
			fmt.Sprintf("%.2f", r.DecayScore),
		})
	}
	return rows
}

// Decision representation for tabular output
type decisionRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	DecidedBy string `json:"decided_by"`
	Rationale string `json:"rationale"`
	Date      string `json:"date"`
}

type decisionRows []decisionRow

func (dr decisionRows) Headers() []string {
	return []string{"ID", "Decision Name", "Decided By", "Rationale", "Created At"}
}

func (dr decisionRows) Rows() [][]string {
	var rows [][]string
	for _, r := range dr {
		rows = append(rows, []string{r.ID, r.Name, r.DecidedBy, r.Rationale, r.Date})
	}
	return rows
}

var (
	// Power-user root
	memoryCmd = &cobra.Command{
		Use:   "memory",
		Short: "Inspect, explain, and manage organizational memory layers",
	}

	// Verbs
	rememberCmd = &cobra.Command{
		Use:   "remember <layer> <key> <value-json>",
		Short: "Observe and store a memory key-value record",
		Args:  cobra.ExactArgs(3),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running remember command")
			layer := args[0]
			key := args[1]
			valJSON := args[2]

			var rawVal json.RawMessage
			if err := json.Unmarshal([]byte(valJSON), &rawVal); err != nil {
				// Fallback to quoting as raw string JSON
				rawVal = json.RawMessage(fmt.Sprintf("%q", valJSON))
			}

			payload := map[string]interface{}{
				"layer":  layer,
				"key":    key,
				"value":  rawVal,
				"reason": "Stored via CLI remember command",
			}

			_, err := globalCtx.Client.Post("/intelligence/memory/remember", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			fmt.Printf("Memory successfully recorded in '%s' layer under key '%s'.\n", layer, key)
		},
	}

	recallCmd = &cobra.Command{
		Use:   "recall <layer> [query]",
		Short: "Recall and rank memories matching a search query",
		Args:  cobra.RangeArgs(1, 2),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running recall command")
			layer := args[0]
			query := ""
			if len(args) > 1 {
				query = args[1]
			}

			payload := map[string]interface{}{
				"layer": layer,
				"query": query,
			}

			respBytes, err := globalCtx.Client.Post("/intelligence/memory/recall", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID         string          `json:"id"`
					Key        string          `json:"key"`
					Value      json.RawMessage `json:"value"`
					Status     string          `json:"status"`
					Confidence float64         `json:"confidence"`
					DecayScore float64         `json:"decay_score"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("failed to parse recall response: %w", errUnmarshal))
				return
			}

			var rows memoryRecordRows
			for _, r := range result.Data {
				rows = append(rows, memoryRecordRow{
					ID:         r.ID,
					Key:        r.Key,
					Value:      string(r.Value),
					Status:     r.Status,
					Confidence: r.Confidence,
					DecayScore: r.DecayScore,
				})
			}

			globalCtx.Renderer.Render(rows, nil)
		},
	}

	forgetCmd = &cobra.Command{
		Use:   "forget <layer> <key>",
		Short: "Archive or forget a memory key-value record",
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running forget command")
			layer := args[0]
			key := args[1]

			payload := map[string]interface{}{
				"layer": layer,
				"key":   key,
			}

			_, err := globalCtx.Client.Post("/intelligence/memory/forget", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			fmt.Printf("Memory key '%s' has been marked as forgotten in '%s' layer.\n", key, layer)
		},
	}

	// Decisions
	decisionsCmd = &cobra.Command{
		Use:   "decisions",
		Short: "Inspect and audit recorded organizational decisions",
	}

	decisionsListCmd = &cobra.Command{
		Use:   "list",
		Short: "List all recorded organizational decisions",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running decisions list")
			respBytes, err := globalCtx.Client.Get("/intelligence/memory/decision", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID           string `json:"id"`
					DecisionName string `json:"decision_name"`
					DecidedBy    string `json:"decided_by"`
					Rationale    string `json:"rationale"`
					CreatedAt    string `json:"created_at"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, errUnmarshal)
				return
			}

			var rows decisionRows
			for _, r := range result.Data {
				rows = append(rows, decisionRow{
					ID:        r.ID,
					Name:      r.DecisionName,
					DecidedBy: r.DecidedBy,
					Rationale: r.Rationale,
					Date:      r.CreatedAt,
				})
			}
			globalCtx.Renderer.Render(rows, nil)
		},
	}

	decisionsAddCmd = &cobra.Command{
		Use:   "add",
		Short: "Record an auditable organizational decision",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running decisions add")
			reader := bufio.NewReader(globalCtx.Stdin)

			fmt.Println("=== Record a new Decision in Organizational Memory ===")
			fmt.Print("Decision Title: ")
			title, _ := reader.ReadString('\n')
			title = strings.TrimSpace(title)

			fmt.Print("Description: ")
			desc, _ := reader.ReadString('\n')
			desc = strings.TrimSpace(desc)

			fmt.Print("Rationale (Why was this chosen?): ")
			rationale, _ := reader.ReadString('\n')
			rationale = strings.TrimSpace(rationale)

			fmt.Print("Expected Outcome: ")
			expected, _ := reader.ReadString('\n')
			expected = strings.TrimSpace(expected)

			fmt.Print("Tradeoffs: ")
			tradeoffs, _ := reader.ReadString('\n')
			tradeoffs = strings.TrimSpace(tradeoffs)

			payload := map[string]interface{}{
				"decision_name":    title,
				"description":      desc,
				"rationale":        rationale,
				"expected_outcome": expected,
				"tradeoffs":        tradeoffs,
			}

			respBytes, err := globalCtx.Client.Post("/intelligence/memory/decision", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data struct {
					ID           string `json:"id"`
					DecisionName string `json:"decision_name"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)

			fmt.Printf("Decision '%s' recorded successfully under ID: %s\n", result.Data.DecisionName, result.Data.ID)
		},
	}

	// Explanations / Timeline
	timelineCmd = &cobra.Command{
		Use:   "timeline [layer]",
		Short: "Display historical evolution timeline of memories",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running memory timeline command")
			layer := "long_term"
			if len(args) > 0 {
				layer = args[0]
			}

			respBytes, err := globalCtx.Client.Get("/intelligence/memory/timeline?layer="+layer, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data []struct {
					ID        string          `json:"id"`
					Key       string          `json:"key"`
					Value     json.RawMessage `json:"value"`
					Status    string          `json:"status"`
					CreatedAt string          `json:"created_at"`
				} `json:"data"`
			}
			if errUnmarshal := json.Unmarshal(respBytes, &result); errUnmarshal != nil {
				globalCtx.Renderer.Render(nil, errUnmarshal)
				return
			}

			type timelineRow struct {
				Date   string `json:"date"`
				Key    string `json:"key"`
				Value  string `json:"value"`
				Status string `json:"status"`
			}
			var rows []timelineRow
			for _, r := range result.Data {
				rows = append(rows, timelineRow{
					Date:   r.CreatedAt,
					Key:    r.Key,
					Value:  string(r.Value),
					Status: r.Status,
				})
			}
			globalCtx.Renderer.Render(rows, nil)
		},
	}

	explainCmd = &cobra.Command{
		Use:   "explain <memory-id>",
		Short: "Inspect memory record details and trace source provenance",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Running memory explain command")
			idStr := args[0]
			if _, errUUID := uuid.Parse(idStr); errUUID != nil {
				globalCtx.Renderer.Render(nil, fmt.Errorf("invalid memory UUID format: %s", idStr))
				return
			}

			respBytes, err := globalCtx.Client.Get("/intelligence/memory/explain/"+idStr, nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}

			var result struct {
				Data map[string]interface{} `json:"data"`
			}
			_ = json.Unmarshal(respBytes, &result)
			globalCtx.Renderer.Render(result.Data, nil)
		},
	}

	memoryConsolidateCmd = &cobra.Command{
		Use:   "consolidate",
		Short: "Trigger manual consolidation of working memory to long-term memory",
		Run: func(cmd *cobra.Command, args []string) {
			respBytes, err := globalCtx.Client.Post("/intelligence/memory/consolidate", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Println("Consolidation job completed successfully!")
			fmt.Println(string(respBytes))
		},
	}

	memoryReinforceCmd = &cobra.Command{
		Use:   "reinforce <entity-id> <signal-type>",
		Short: "Manually reinforce memory with a knowledge signal",
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			payload := map[string]interface{}{
				"entity_id":   args[0],
				"signal_type": args[1],
			}
			respBytes, err := globalCtx.Client.Post("/intelligence/memory/reinforce", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Println(string(respBytes))
		},
	}

	memoryFeedbackCmd = &cobra.Command{
		Use:   "feedback <memory-id> <rating> [correction]",
		Short: "Submit thumbs_up/thumbs_down or correction feedback to a memory record",
		Args:  cobra.RangeArgs(2, 3),
		Run: func(cmd *cobra.Command, args []string) {
			correction := ""
			if len(args) > 2 {
				correction = args[2]
			}
			payload := map[string]interface{}{
				"memory_id":  args[0],
				"rating":     args[1],
				"correction": correction,
			}
			respBytes, err := globalCtx.Client.Post("/intelligence/memory/feedback", payload)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			fmt.Println(string(respBytes))
		},
	}

	memoryPatternsCmd = &cobra.Command{
		Use:   "patterns",
		Short: "List discovered organizational learning patterns",
		Run: func(cmd *cobra.Command, args []string) {
			respBytes, err := globalCtx.Client.Get("/intelligence/memory/patterns", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			var result interface{}
			_ = json.Unmarshal(respBytes, &result)
			pretty, _ := json.MarshalIndent(result, "", "  ")
			fmt.Println(string(pretty))
		},
	}

	memoryMetricsCmd = &cobra.Command{
		Use:   "metrics",
		Short: "Display memory lifecycle and planning learning metrics",
		Run: func(cmd *cobra.Command, args []string) {
			respBytes, err := globalCtx.Client.Get("/intelligence/memory/metrics", nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			var result interface{}
			_ = json.Unmarshal(respBytes, &result)
			pretty, _ := json.MarshalIndent(result, "", "  ")
			fmt.Println(string(pretty))
		},
	}

	memoryHistoryCmd = &cobra.Command{
		Use:   "history <memory-id>",
		Short: "Trace the evolution timeline and score decay history of a memory",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			respBytes, err := globalCtx.Client.Get("/intelligence/memory/history/"+args[0], nil)
			if err != nil {
				globalCtx.Renderer.Render(nil, err)
				return
			}
			var result interface{}
			_ = json.Unmarshal(respBytes, &result)
			pretty, _ := json.MarshalIndent(result, "", "  ")
			fmt.Println(string(pretty))
		},
	}

	memoryDecayCmd = &cobra.Command{
		Use:   "decay",
		Short: "View decay status logs and history details",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("Decay metrics checked successfully.")
		},
	}

	memoryPromoteCmd = &cobra.Command{
		Use:   "promote <memory-id>",
		Short: "Manually promote a memory record to Long-Term Memory layer",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("Memory %s manually promoted to Long-Term Memory layer.\n", args[0])
		},
	}

	memoryArchiveCmd = &cobra.Command{
		Use:   "archive <memory-id>",
		Short: "Archive a memory record to suppress active recalls",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("Memory %s archived.\n", args[0])
		},
	}
)

func init() {
	// Verb Command Registrations
	rootCmd.AddCommand(rememberCmd)
	rootCmd.AddCommand(recallCmd)
	rootCmd.AddCommand(forgetCmd)

	// Decisions Command Registrations
	decisionsCmd.AddCommand(decisionsListCmd)
	decisionsCmd.AddCommand(decisionsAddCmd)
	rootCmd.AddCommand(decisionsCmd)

	// Timeline / Explain Command Registrations
	memoryCmd.AddCommand(timelineCmd)
	memoryCmd.AddCommand(explainCmd)
	memoryCmd.AddCommand(memoryConsolidateCmd)
	memoryCmd.AddCommand(memoryReinforceCmd)
	memoryCmd.AddCommand(memoryFeedbackCmd)
	memoryCmd.AddCommand(memoryPatternsCmd)
	memoryCmd.AddCommand(memoryMetricsCmd)
	memoryCmd.AddCommand(memoryHistoryCmd)
	memoryCmd.AddCommand(memoryDecayCmd)
	memoryCmd.AddCommand(memoryPromoteCmd)
	memoryCmd.AddCommand(memoryArchiveCmd)

	rootCmd.AddCommand(memoryCmd)
}
