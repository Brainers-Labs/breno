package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/spf13/cobra"
)

var (
	diffFrom string
	diffTo   string
	pathFrom string
	pathTo   string
)

var graphCmd = &cobra.Command{
	Use:   "graph",
	Short: "Explore and analyze the Organizational Digital Twin Knowledge Graph",
}

var graphShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Render visual or text layout of subgraphs",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/graph", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Digital Twin Knowledge Graph Subgraph ===")
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Find shortest organizational connection between nodes",
	Run: func(cmd *cobra.Command, args []string) {
		if pathFrom == "" || pathTo == "" {
			fmt.Println("Error: --from and --to flags are required")
			return
		}
		params := url.Values{}
		params.Set("from", pathFrom)
		params.Set("to", pathTo)
		respBytes, err := globalCtx.Client.Get("/graph/path?"+params.Encode(), nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Path from %s to %s ===\n", pathFrom, pathTo)
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphSearchCmd = &cobra.Command{
	Use:   "search [query]",
	Short: "Search graph entities and attributes",
	Run: func(cmd *cobra.Command, args []string) {
		q := ""
		if len(args) > 0 {
			q = args[0]
		}
		params := url.Values{}
		params.Set("query", q)
		respBytes, err := globalCtx.Client.Post("/graph/search?"+params.Encode(), nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Search Results for '%s' ===\n", q)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var g7ExplainCmd = &cobra.Command{
	Use:   "explain [entity-id]",
	Short: "Explain entity connections and evidence source",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := args[0]
		respBytes, err := globalCtx.Client.Get("/graph/node/"+id, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Twin ID Explanation for node %s ===\n", id)
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export graph structure as JSON",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/graph", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println(string(respBytes))
	},
}

var graphTimelineCmd = &cobra.Command{
	Use:   "timeline [entity-id]",
	Short: "Display temporal evolution of graph entities",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := args[0]
		respBytes, err := globalCtx.Client.Get("/graph/timeline/"+id, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Temporal Version Timeline for %s ===\n", id)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphEvolveCmd = &cobra.Command{
	Use:   "evolve",
	Short: "Display community Louvain evolution and updates over time",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/graph/gds/metrics", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Louvain Cluster Community Evolution ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var g7ImpactCmd = &cobra.Command{
	Use:   "impact [entity-id]",
	Short: "Compute downstream blast radius impact analysis",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := args[0]
		respBytes, err := globalCtx.Client.Get("/graph/blast-radius/"+id, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Blast Radius Impact Analysis for %s ===\n", id)
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var g7QueryCmd = &cobra.Command{
	Use:   "query [nlp-string]",
	Short: "Perform semantic graph query translation and search",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		nlp := args[0]
		reqBody, _ := json.Marshal(map[string]string{"query": nlp})
		respBytes, err := globalCtx.Client.Post("/graph/query", bytes.NewBuffer(reqBody))
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== NLP Translation Query Result ===")
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphDiffCmd = &cobra.Command{
	Use:   "diff",
	Short: "Compare Digital Twin changes between two timestamps",
	Run: func(cmd *cobra.Command, args []string) {
		if diffFrom == "" || diffTo == "" {
			fmt.Println("Error: --from and --to flags are required (YYYY-MM-DD format)")
			return
		}
		params := url.Values{}
		params.Set("from", diffFrom)
		params.Set("to", diffTo)
		respBytes, err := globalCtx.Client.Get("/graph/diff?"+params.Encode(), nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Graph Diff comparing %s to %s ===\n", diffFrom, diffTo)
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphMetricsCmd = &cobra.Command{
	Use:   "metrics",
	Short: "View cached PageRank centrality and degree metrics",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/graph/gds/metrics", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Cached GDS Node Metrics ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var graphHealthCmd = &cobra.Command{
	Use:   "health",
	Short: "Compute and display overall organizational twin health indices",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/graph/health", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Organizational Twin Health Metrics ===")
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

func init() {
	graphPathCmd.Flags().StringVar(&pathFrom, "from", "", "Shortest path start node id")
	graphPathCmd.Flags().StringVar(&pathTo, "to", "", "Shortest path end node id")
	_ = graphPathCmd.MarkFlagRequired("from")
	_ = graphPathCmd.MarkFlagRequired("to")

	graphDiffCmd.Flags().StringVar(&diffFrom, "from", "", "Comparison start date (YYYY-MM-DD)")
	graphDiffCmd.Flags().StringVar(&diffTo, "to", "", "Comparison end date (YYYY-MM-DD)")
	_ = graphDiffCmd.MarkFlagRequired("from")
	_ = graphDiffCmd.MarkFlagRequired("to")

	graphCmd.AddCommand(graphShowCmd)
	graphCmd.AddCommand(graphPathCmd)
	graphCmd.AddCommand(graphSearchCmd)
	graphCmd.AddCommand(g7ExplainCmd)
	graphCmd.AddCommand(graphExportCmd)
	graphCmd.AddCommand(graphTimelineCmd)
	graphCmd.AddCommand(graphEvolveCmd)
	graphCmd.AddCommand(g7ImpactCmd)
	graphCmd.AddCommand(g7QueryCmd)
	graphCmd.AddCommand(graphDiffCmd)
	graphCmd.AddCommand(graphMetricsCmd)
	graphCmd.AddCommand(graphHealthCmd)

	rootCmd.AddCommand(graphCmd)
}
