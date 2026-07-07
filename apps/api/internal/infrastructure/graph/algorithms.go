package graph

import (
	"sort"

	"company-brain/api/internal/domain/graph"
)

// Edge is a directed edge between two node IDs, exported from the graph store.
type Edge struct {
	Src string
	Dst string
}

const (
	pageRankDamping    = 0.85
	pageRankIterations = 30
	labelPropMaxRounds = 20
)

// ComputeGraphAlgorithms runs degree, PageRank (power iteration), Brandes
// betweenness, and label-propagation community detection over an exported
// edge list. All algorithms are exact, standard implementations — this file
// replaced fabricated placeholders (community was previously id(n) % 5).
// Complexity: PageRank O(iters·E), betweenness O(V·E) — fine for the graph
// sizes this product handles today; revisit with real GDS at >10^5 nodes.
func ComputeGraphAlgorithms(nodeIDs []string, edges []Edge) map[string]*graph.NodeAlgorithmResult {
	results := make(map[string]*graph.NodeAlgorithmResult, len(nodeIDs))
	for _, id := range nodeIDs {
		results[id] = &graph.NodeAlgorithmResult{}
	}

	// Adjacency: directed for PageRank, undirected for degree, betweenness,
	// and community detection.
	out := make(map[string][]string, len(nodeIDs))
	undirected := make(map[string][]string, len(nodeIDs))
	for _, e := range edges {
		if _, ok := results[e.Src]; !ok {
			continue
		}
		if _, ok := results[e.Dst]; !ok {
			continue
		}
		out[e.Src] = append(out[e.Src], e.Dst)
		undirected[e.Src] = append(undirected[e.Src], e.Dst)
		undirected[e.Dst] = append(undirected[e.Dst], e.Src)
	}

	for id := range results {
		results[id].Degree = len(undirected[id])
	}

	for id, pr := range pageRank(nodeIDs, out) {
		results[id].PageRank = pr
	}
	for id, bc := range brandesBetweenness(nodeIDs, undirected) {
		results[id].Betweenness = bc
	}
	for id, c := range labelPropagation(nodeIDs, undirected) {
		results[id].Community = c
	}
	return results
}

// pageRank runs standard power iteration with damping over directed edges.
// Dangling-node mass is redistributed uniformly each round.
func pageRank(nodeIDs []string, out map[string][]string) map[string]float64 {
	n := len(nodeIDs)
	if n == 0 {
		return map[string]float64{}
	}
	rank := make(map[string]float64, n)
	for _, id := range nodeIDs {
		rank[id] = 1.0 / float64(n)
	}

	for i := 0; i < pageRankIterations; i++ {
		next := make(map[string]float64, n)
		dangling := 0.0
		for _, id := range nodeIDs {
			targets := out[id]
			if len(targets) == 0 {
				dangling += rank[id]
				continue
			}
			share := rank[id] / float64(len(targets))
			for _, t := range targets {
				next[t] += share
			}
		}
		base := (1.0-pageRankDamping)/float64(n) + pageRankDamping*dangling/float64(n)
		for _, id := range nodeIDs {
			next[id] = base + pageRankDamping*next[id]
		}
		rank = next
	}
	return rank
}

// brandesBetweenness computes exact betweenness centrality on the
// unweighted, undirected graph (Brandes 2001).
func brandesBetweenness(nodeIDs []string, adj map[string][]string) map[string]float64 {
	bc := make(map[string]float64, len(nodeIDs))
	for _, id := range nodeIDs {
		bc[id] = 0
	}

	for _, s := range nodeIDs {
		// BFS from s
		stack := make([]string, 0, len(nodeIDs))
		preds := make(map[string][]string)
		sigma := map[string]float64{s: 1}
		dist := map[string]int{s: 0}
		queue := []string{s}

		for len(queue) > 0 {
			v := queue[0]
			queue = queue[1:]
			stack = append(stack, v)
			for _, w := range adj[v] {
				if _, seen := dist[w]; !seen {
					dist[w] = dist[v] + 1
					queue = append(queue, w)
				}
				if dist[w] == dist[v]+1 {
					sigma[w] += sigma[v]
					preds[w] = append(preds[w], v)
				}
			}
		}

		// Accumulation in reverse BFS order
		delta := make(map[string]float64)
		for i := len(stack) - 1; i >= 0; i-- {
			w := stack[i]
			for _, v := range preds[w] {
				delta[v] += (sigma[v] / sigma[w]) * (1 + delta[w])
			}
			if w != s {
				bc[w] += delta[w]
			}
		}
	}

	// Undirected graph: each pair counted twice.
	for id := range bc {
		bc[id] /= 2
	}
	return bc
}

// labelPropagation detects communities by iteratively adopting the most
// frequent label among neighbors, with deterministic smallest-label
// tie-breaking. Converges in a handful of rounds on typical graphs.
func labelPropagation(nodeIDs []string, adj map[string][]string) map[string]int64 {
	label := make(map[string]int64, len(nodeIDs))
	sorted := make([]string, len(nodeIDs))
	copy(sorted, nodeIDs)
	sort.Strings(sorted)
	for i, id := range sorted {
		label[id] = int64(i)
	}

	for round := 0; round < labelPropMaxRounds; round++ {
		changed := false
		for _, id := range sorted {
			neighbors := adj[id]
			if len(neighbors) == 0 {
				continue
			}
			counts := make(map[int64]int)
			for _, nb := range neighbors {
				counts[label[nb]]++
			}
			best := label[id]
			bestCount := 0
			// Deterministic: highest count, then smallest label wins.
			labels := make([]int64, 0, len(counts))
			for l := range counts {
				labels = append(labels, l)
			}
			sort.Slice(labels, func(i, j int) bool { return labels[i] < labels[j] })
			for _, l := range labels {
				if counts[l] > bestCount {
					best = l
					bestCount = counts[l]
				}
			}
			if best != label[id] {
				label[id] = best
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Renumber communities densely from 0 for stable output.
	remap := make(map[int64]int64)
	var nextID int64
	for _, id := range sorted {
		if _, ok := remap[label[id]]; !ok {
			remap[label[id]] = nextID
			nextID++
		}
		label[id] = remap[label[id]]
	}
	return label
}
