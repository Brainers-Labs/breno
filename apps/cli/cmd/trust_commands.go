package cmd

import (
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
	"net/url"
)

var (
	entityTypeParam string
)

var trustCmd = &cobra.Command{
	Use:   "trust",
	Short: "Manage and audit the Platform Trust Layer & AI Observability",
}

var trustDashboardCmd = &cobra.Command{
	Use:   "dashboard",
	Short: "View system-wide trust metrics dashboard",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/trust/metrics", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Platform Trust & AI Observability Dashboard ===")
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustAuditCmd = &cobra.Command{
	Use:   "audit [history-id]",
	Short: "View step-by-step grounding and reasoning audit of a query",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		historyID := args[0]
		respBytes, err := globalCtx.Client.Get("/trust/reasoning/"+historyID, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Grounding & Reasoning Audit for %s ===\n", historyID)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustExplainCmd = &cobra.Command{
	Use:   "explain [entity-id]",
	Short: "Explain reasoning and confidence metrics behind an action or entity",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := args[0]
		respBytes, err := globalCtx.Client.Get("/trust/explain/"+id, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		fmt.Printf("=== Reasoning Explanation for %s ===\n", id)
		fmt.Printf("Explanation:\n%v\n", result["explanation"])
		if result["details"] != nil {
			fmt.Printf("Details: %v\n", result["details"])
		}
	},
}

var trustProvenanceCmd = &cobra.Command{
	Use:   "provenance [entity-id]",
	Short: "View complete lineage history and source references of an entity",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := args[0]
		respBytes, err := globalCtx.Client.Get("/trust/provenance/"+id, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Upstream Lineage & Provenance for %s ===\n", id)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustConflictsCmd = &cobra.Command{
	Use:   "conflicts",
	Short: "List active data and knowledge conflicts detected by the system",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/trust/conflicts", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Active Knowledge & Data Conflicts ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustAlertsCmd = &cobra.Command{
	Use:   "alerts",
	Short: "List active hallucination and low-confidence alerts",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/trust/alerts", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Active Trust Alerts ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustMetricsCmd = &cobra.Command{
	Use:   "metrics",
	Short: "View AI execution telemetry metrics",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/trust/metrics", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== AI Execution Telemetry Metrics ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustTraceCmd = &cobra.Command{
	Use:   "trace [correlation-id]",
	Short: "Trace full lifecycle path of a query correlation ID",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		corrID := args[0]
		respBytes, err := globalCtx.Client.Get("/events/trace/"+corrID, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Trust Event Execution Path for %s ===\n", corrID)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var trustEntityCmd = &cobra.Command{
	Use:   "entity [entity-id]",
	Short: "Check multi-dimensional trust score of a specific entity",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		entityID := args[0]
		params := url.Values{}
		params.Set("type", entityTypeParam)

		respBytes, err := globalCtx.Client.Get("/trust/entity/"+entityID+"?"+params.Encode(), nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Trust Score & Freshness Audit for %s:%s ===\n", entityTypeParam, entityID)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

func init() {
	trustEntityCmd.Flags().StringVar(&entityTypeParam, "type", "chunk", "The type of the entity (e.g. chunk, memory, decision)")

	trustCmd.AddCommand(trustDashboardCmd)
	trustCmd.AddCommand(trustAuditCmd)
	trustCmd.AddCommand(trustExplainCmd)
	trustCmd.AddCommand(trustProvenanceCmd)
	trustCmd.AddCommand(trustConflictsCmd)
	trustCmd.AddCommand(trustAlertsCmd)
	trustCmd.AddCommand(trustMetricsCmd)
	trustCmd.AddCommand(trustTraceCmd)
	trustCmd.AddCommand(trustEntityCmd)

	rootCmd.AddCommand(trustCmd)
}
