package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

type graphStats struct {
	TotalEntities           int     `json:"total_entities" yaml:"total_entities"`
	TotalRelationships      int     `json:"total_relationships" yaml:"total_relationships"`
	AverageNodeDegree       float64 `json:"average_node_degree" yaml:"average_node_degree"`
	ConnectedComponents     int     `json:"connected_components" yaml:"connected_components"`
	IsolatedNodes           int     `json:"isolated_nodes" yaml:"isolated_nodes"`
	GraphDensity            float64 `json:"graph_density" yaml:"graph_density"`
	LargestEntityType       string  `json:"largest_entity_type" yaml:"largest_entity_type"`
	LargestRelationshipType string  `json:"largest_relationship_type" yaml:"largest_relationship_type"`
	AverageEvidencePerNode  float64 `json:"average_evidence_per_node" yaml:"average_evidence_per_node"`
	ProcessingSuccessRate   float64 `json:"processing_success_rate" yaml:"processing_success_rate"`
}

func (g graphStats) Headers() []string {
	return []string{"Metric", "Value"}
}

func (g graphStats) Rows() [][]string {
	return [][]string{
		{"Total Entities", fmt.Sprintf("%d", g.TotalEntities)},
		{"Total Relationships", fmt.Sprintf("%d", g.TotalRelationships)},
		{"Average Node Degree", fmt.Sprintf("%.2f", g.AverageNodeDegree)},
		{"Connected Components", fmt.Sprintf("%d", g.ConnectedComponents)},
		{"Isolated Nodes", fmt.Sprintf("%d", g.IsolatedNodes)},
		{"Graph Density", fmt.Sprintf("%.4f", g.GraphDensity)},
		{"Largest Entity Type", g.LargestEntityType},
		{"Largest Relationship Type", g.LargestRelationshipType},
		{"Average Evidence Per Node", fmt.Sprintf("%.2f", g.AverageEvidencePerNode)},
		{"Processing Success Rate", fmt.Sprintf("%.1f%%", g.ProcessingSuccessRate*100)},
	}
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show current workspace status and graph statistics",
	Run: func(cmd *cobra.Command, args []string) {
		globalCtx.Logger.Println("Running status command")

		respBytes, err := globalCtx.Client.Get("/graph/statistics", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}

		var stats graphStats
		if errUnmarshal := json.Unmarshal(respBytes, &stats); errUnmarshal != nil {
			globalCtx.Renderer.Render(nil, fmt.Errorf("failed to parse statistics response: %w", errUnmarshal))
			return
		}

		globalCtx.Renderer.Render(stats, nil)
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
