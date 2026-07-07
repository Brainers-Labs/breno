package graph

import (
	"time"

	"github.com/google/uuid"
)

// TwinIdentity represents the universal identifier and tracking attributes for a node in the digital twin.
type TwinIdentity struct {
	TwinID       uuid.UUID `json:"twin_id"`
	EntityID     string    `json:"entity_id"`
	VersionID    int       `json:"version_id"`
	SourceSystem string    `json:"source_system"`
	SourceID     string    `json:"source_id"`
	Confidence   float64   `json:"confidence"`
	Authority    string    `json:"authority"`
	Freshness    float64   `json:"freshness"`
	CreatedBy    string    `json:"created_by"`
	LastObserved time.Time `json:"last_observed"`
}

// StateLayer models runtime metrics, availability, workload, and performance indicators.
type StateLayer struct {
	Status       string    `json:"status"` // e.g. "Active", "Inactive"
	Availability float64   `json:"availability"`
	BurnoutRisk  float64   `json:"burnout_risk"`
	Workload     float64   `json:"workload"`
	Timezone     string    `json:"timezone"`
	Location     string    `json:"location"`
	LastActive   time.Time `json:"last_active"`
	Capacity     int       `json:"capacity"`
	Performance  float64   `json:"performance"`
}

// ProcessStep represents a step inside an executable business process.
type ProcessStep struct {
	StepID       string   `json:"step_id"`
	Name         string   `json:"name"`
	Owner        string   `json:"owner"`
	DurationMs   int64    `json:"duration_ms"`
	SLA          int64    `json:"sla"`
	RiskScore    float64  `json:"risk_score"`
	Cost         float64  `json:"cost"`
	Dependencies []string `json:"dependencies"`
	Outcome      string   `json:"outcome"`
}

// BlastRadius details the downstream impact of structural or operational changes.
type BlastRadius struct {
	NodeID            string   `json:"node_id"`
	DirectImpactCount int      `json:"direct_impact_count"`
	IndirectImpact    int      `json:"indirect_impact"`
	EstimatedCost     float64  `json:"estimated_cost"`
	AffectedEmployees []string `json:"affected_employees"`
	AffectedProcesses []string `json:"affected_processes"`
	AffectedPolicies  []string `json:"affected_policies"`
	AffectedDecisions []string `json:"affected_decisions"`
	AffectedCustomers []string `json:"affected_customers"`
}

// GraphDiff captures differences between two points in time.
type GraphDiff struct {
	FromTime     time.Time       `json:"from_time"`
	ToTime       time.Time       `json:"to_time"`
	NewNodes     []*Entity       `json:"new_nodes"`
	RemovedNodes []*Entity       `json:"removed_nodes"`
	UpdatedNodes []*Entity       `json:"updated_nodes"`
	NewEdges     []*Relationship `json:"new_edges"`
	RemovedEdges []*Relationship `json:"removed_edges"`
	UpdatedEdges []*Relationship `json:"updated_edges"`
}

// NodeMetric represents cached centrality and community values.
type NodeMetric struct {
	ID           uuid.UUID `json:"id"`
	OrgID        uuid.UUID `json:"org_id"`
	NodeID       string    `json:"node_id"`
	PageRank     float64   `json:"pagerank"`
	Betweenness  float64   `json:"betweenness"`
	Community    int64     `json:"community"`
	Degree       int       `json:"degree"`
	CalculatedAt time.Time `json:"calculated_at"`
}

// NodeAlgorithmResult carries computed graph metrics for one node.
type NodeAlgorithmResult struct {
	Degree      int     `json:"degree"`
	PageRank    float64 `json:"pagerank"`
	Betweenness float64 `json:"betweenness"`
	Community   int64   `json:"community"`
}

// GraphHealthScore represents organization-wide knowledge and structural scores.
type GraphHealthScore struct {
	ID                 uuid.UUID `json:"id"`
	OrgID              uuid.UUID `json:"org_id"`
	KnowledgeDensity   float64   `json:"knowledge_density"`
	DocCoverage        float64   `json:"doc_coverage"`
	Freshness          float64   `json:"freshness"`
	DecisionConfidence float64   `json:"decision_confidence"`
	ComplianceRate     float64   `json:"compliance_rate"`
	OverallScore       float64   `json:"overall_score"`
	CalculatedAt       time.Time `json:"calculated_at"`
}
