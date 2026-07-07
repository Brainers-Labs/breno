package graph

import (
	"testing"
)

// Barbell graph: two triangles {a,b,c} and {d,e,f} joined by bridge c—d.
// Known properties: c and d have the highest betweenness (all cross-cluster
// shortest paths pass through them), the two triangles form two communities,
// and every node has a real degree.
func barbell() ([]string, []Edge) {
	nodes := []string{"a", "b", "c", "d", "e", "f"}
	edges := []Edge{
		{"a", "b"}, {"b", "c"}, {"c", "a"}, // triangle 1
		{"d", "e"}, {"e", "f"}, {"f", "d"}, // triangle 2
		{"c", "d"}, // bridge
	}
	return nodes, edges
}

func TestComputeGraphAlgorithms_Degree(t *testing.T) {
	nodes, edges := barbell()
	res := ComputeGraphAlgorithms(nodes, edges)

	if res["c"].Degree != 3 || res["d"].Degree != 3 {
		t.Errorf("bridge nodes should have degree 3, got c=%d d=%d", res["c"].Degree, res["d"].Degree)
	}
	if res["a"].Degree != 2 || res["f"].Degree != 2 {
		t.Errorf("triangle nodes should have degree 2, got a=%d f=%d", res["a"].Degree, res["f"].Degree)
	}
}

func TestComputeGraphAlgorithms_BetweennessBridgeDominates(t *testing.T) {
	nodes, edges := barbell()
	res := ComputeGraphAlgorithms(nodes, edges)

	for _, peripheral := range []string{"a", "b", "e", "f"} {
		if res["c"].Betweenness <= res[peripheral].Betweenness {
			t.Errorf("bridge node c betweenness (%f) must exceed %s (%f)",
				res["c"].Betweenness, peripheral, res[peripheral].Betweenness)
		}
		if res["d"].Betweenness <= res[peripheral].Betweenness {
			t.Errorf("bridge node d betweenness (%f) must exceed %s (%f)",
				res["d"].Betweenness, peripheral, res[peripheral].Betweenness)
		}
	}
}

func TestComputeGraphAlgorithms_CommunitiesSplitAtBridge(t *testing.T) {
	nodes, edges := barbell()
	res := ComputeGraphAlgorithms(nodes, edges)

	// Each triangle must be internally consistent.
	if res["a"].Community != res["b"].Community {
		t.Errorf("a and b share a triangle but got communities %d vs %d", res["a"].Community, res["b"].Community)
	}
	if res["d"].Community != res["e"].Community || res["e"].Community != res["f"].Community {
		t.Errorf("d/e/f share a triangle but got %d/%d/%d",
			res["d"].Community, res["e"].Community, res["f"].Community)
	}
	// The old fabricated implementation (id % 5) produced ~5 communities on
	// any graph; real label propagation on a barbell yields at most 2.
	seen := map[int64]bool{}
	for _, r := range res {
		seen[r.Community] = true
	}
	if len(seen) > 2 {
		t.Errorf("barbell graph should form at most 2 communities, got %d", len(seen))
	}
}

func TestComputeGraphAlgorithms_PageRankSumsToOne(t *testing.T) {
	nodes, edges := barbell()
	res := ComputeGraphAlgorithms(nodes, edges)

	var sum float64
	for _, r := range res {
		if r.PageRank <= 0 {
			t.Fatalf("every node must have positive PageRank")
		}
		sum += r.PageRank
	}
	if sum < 0.99 || sum > 1.01 {
		t.Errorf("PageRank must be a probability distribution, sum=%f", sum)
	}
}

func TestComputeGraphAlgorithms_EmptyGraph(t *testing.T) {
	res := ComputeGraphAlgorithms(nil, nil)
	if len(res) != 0 {
		t.Errorf("empty graph should produce empty results")
	}
}

func TestComputeGraphAlgorithms_IgnoresEdgesToUnknownNodes(t *testing.T) {
	res := ComputeGraphAlgorithms([]string{"a"}, []Edge{{"a", "ghost"}, {"ghost", "a"}})
	if res["a"].Degree != 0 {
		t.Errorf("edges to unknown nodes must be ignored, degree=%d", res["a"].Degree)
	}
}
