// ABOUTME: Tests for the flowchart layout engine: ranks, crossing reduction,
// ABOUTME: placement, orientation flips, size limits, and rendered geometry.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"reflect"
	"testing"
)

// orderedRanks mirrors the upstream test helper (mermaid.rs:4257): parse,
// compute ranks, bucket node indices per rank in ascending node-index order,
// then reorder with orderRanks.
func orderedRanks(t *testing.T, src string) (*graph, []int, [][]int) {
	t.Helper()
	g := mustParseGraph(t, src)
	ranks := computeRanks(g)
	maxRank := 0
	for _, r := range ranks {
		maxRank = max(maxRank, r)
	}
	byRank := make([][]int, maxRank+1)
	for idx, r := range ranks {
		byRank[r] = append(byRank[r], idx)
	}
	orderRanks(byRank, g.edges, ranks)
	return g, ranks, byRank
}

// posFromRows flattens by-rank rows into a node-indexed position table.
func posFromRows(g *graph, byRank [][]int) []int {
	pos := make([]int, len(g.nodes))
	for _, row := range byRank {
		for i, v := range row {
			pos[v] = i
		}
	}
	return pos
}

// Ports ranks_ignore_back_edges (mermaid.rs:3866).
func TestRanksIgnoreBackEdges(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A-->B\n B-->C\n C-->A")
	r := computeRanks(g)
	if r[nodeIdx(t, g, "A")] != 0 {
		t.Errorf("rank(A) = %d, want 0", r[nodeIdx(t, g, "A")])
	}
	if r[nodeIdx(t, g, "B")] != 1 {
		t.Errorf("rank(B) = %d, want 1", r[nodeIdx(t, g, "B")])
	}
	if r[nodeIdx(t, g, "C")] != 2 {
		t.Errorf("rank(C) = %d, want 2", r[nodeIdx(t, g, "C")])
	}
}

// Ports order_ranks_removes_avoidable_crossing (mermaid.rs:4269).
func TestOrderRanksRemovesAvoidableCrossing(t *testing.T) {
	g, ranks, byRank := orderedRanks(t, "graph TD\n C[ccc]\n D[ddd]\n A --> D\n B --> C")
	pos := posFromRows(g, byRank)
	if c := countCrossings(g.edges, ranks, pos); c != 0 {
		t.Errorf("crossings = %d, want 0", c)
	}
	if pos[nodeIdx(t, g, "D")] >= pos[nodeIdx(t, g, "C")] {
		t.Errorf("D follows parent A leftward: pos(D)=%d pos(C)=%d",
			pos[nodeIdx(t, g, "D")], pos[nodeIdx(t, g, "C")])
	}
}

// Ports order_ranks_keeps_crossing_free_order (mermaid.rs:4283).
func TestOrderRanksKeepsCrossingFreeOrder(t *testing.T) {
	g, ranks, byRank := orderedRanks(t, "graph TD\n A --> C\n B --> D")
	if want := []int{nodeIdx(t, g, "A"), nodeIdx(t, g, "B")}; !reflect.DeepEqual(byRank[0], want) {
		t.Errorf("byRank[0] = %v, want %v", byRank[0], want)
	}
	if want := []int{nodeIdx(t, g, "C"), nodeIdx(t, g, "D")}; !reflect.DeepEqual(byRank[1], want) {
		t.Errorf("byRank[1] = %v, want %v", byRank[1], want)
	}
	pos := posFromRows(g, byRank)
	if c := countCrossings(g.edges, ranks, pos); c != 0 {
		t.Errorf("crossings = %d, want 0", c)
	}
}

// Ports three_layer_weave_untangles (mermaid.rs:4312).
func TestThreeLayerWeaveUntangles(t *testing.T) {
	g, ranks, byRank := orderedRanks(t,
		"graph TD\n X[x]\n Y[y]\n A --> Y\n B --> X\n X --> Q\n Y --> P\n P[p]\n Q[q]")
	pos := posFromRows(g, byRank)
	if c := countCrossings(g.edges, ranks, pos); c != 0 {
		t.Errorf("both layers untangle: crossings = %d, want 0", c)
	}
}

// Go-specific: computeRanks starts cycle-only components at their lowest
// node index and keeps forward/cross edges to finished nodes (mermaid.rs:2976).
func TestComputeRanksCycleOnlyComponent(t *testing.T) {
	// B --> C --> B is a cycle with no indegree-0 entry; the DFS must start
	// at the lowest node index (B, created first).
	g := mustParseGraph(t, "graph TD\n B --> C\n C --> B")
	r := computeRanks(g)
	if r[nodeIdx(t, g, "B")] != 0 || r[nodeIdx(t, g, "C")] != 1 {
		t.Errorf("ranks = %v, want B=0 C=1", r)
	}
}

// Go-specific: parallel duplicate edges are kept in the adjacency and weigh
// the longest-path relaxation harmlessly (mermaid.rs:2967).
func TestComputeRanksParallelEdges(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A --> B\n A --> B")
	r := computeRanks(g)
	if r[nodeIdx(t, g, "A")] != 0 || r[nodeIdx(t, g, "B")] != 1 {
		t.Errorf("ranks = %v, want A=0 B=1", r)
	}
}

// Go-specific: self edges never contribute to ranks (mermaid.rs:2950).
func TestComputeRanksIgnoresSelfEdges(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A --> A\n A --> B")
	r := computeRanks(g)
	if r[nodeIdx(t, g, "A")] != 0 || r[nodeIdx(t, g, "B")] != 1 {
		t.Errorf("ranks = %v, want A=0 B=1", r)
	}
}

// Go-specific: assignTracks sorts the full 5-tuple lexicographically and
// packs greedily first-fit; spans merge into one track when separated by two
// columns or sharing an endpoint (mermaid.rs:2398).
func TestAssignTracksPackingRules(t *testing.T) {
	// Overlapping spans with distinct endpoints need separate tracks.
	spans := []trackSpan{
		{s: 0, e: 4, from: 0, to: 1, edge: 0},
		{s: 3, e: 8, from: 2, to: 3, edge: 1},
	}
	assigned, count := assignTracks(spans)
	if count != 2 {
		t.Errorf("track count = %d, want 2", count)
	}
	if assigned[0].slot == assigned[1].slot {
		t.Errorf("overlapping spans must not share a track: %+v", assigned)
	}

	// A two-column gap (e2 + 2 <= s) lets spans share a track.
	spans = []trackSpan{
		{s: 0, e: 4, from: 0, to: 1, edge: 0},
		{s: 6, e: 9, from: 2, to: 3, edge: 1},
	}
	_, count = assignTracks(spans)
	if count != 1 {
		t.Errorf("gap-separated spans share a track: count = %d, want 1", count)
	}

	// A shared source merges even when overlapping.
	spans = []trackSpan{
		{s: 0, e: 4, from: 0, to: 1, edge: 0},
		{s: 2, e: 8, from: 0, to: 3, edge: 1},
	}
	_, count = assignTracks(spans)
	if count != 1 {
		t.Errorf("shared-source spans share a track: count = %d, want 1", count)
	}

	// Sorted-span order: results are keyed by edge index, deterministic
	// regardless of input order.
	a := []trackSpan{{0, 4, 0, 1, 0}, {3, 8, 2, 3, 1}}
	b := []trackSpan{{3, 8, 2, 3, 1}, {0, 4, 0, 1, 0}}
	aAssigned, _ := assignTracks(a)
	bAssigned, _ := assignTracks(b)
	if !reflect.DeepEqual(aAssigned, bAssigned) {
		t.Errorf("assignTracks must not depend on input order: %v vs %v", aAssigned, bAssigned)
	}
}

// Go-specific: assignPositions packs a row from zero with sep separation and
// rounds half away from zero after shifting the minimum left edge to zero
// (mermaid.rs:2527).
func TestAssignPositionsPacksRow(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A\n B\n C")
	byRank := [][]int{{0, 1, 2}}
	// Sizes 4, 6, 2 with sep 3: centers 2, 10, 17; min left edge is 0.
	centers := assignPositions(byRank, []int{4, 6, 2}, 3, g.edges, []int{0, 0, 0})
	if want := []int{2, 10, 17}; !reflect.DeepEqual(centers, want) {
		t.Errorf("centers = %v, want %v", centers, want)
	}
}

// Go-specific: a single child under two parents relaxes to their midpoint.
func TestAssignPositionsCentersChild(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A --> C\n B --> C")
	ranks := computeRanks(g)
	byRank := [][]int{{nodeIdx(t, g, "A"), nodeIdx(t, g, "B")}, {nodeIdx(t, g, "C")}}
	centers := assignPositions(byRank, []int{5, 5, 5}, 3, g.edges, ranks)
	a, b, c := centers[nodeIdx(t, g, "A")], centers[nodeIdx(t, g, "B")], centers[nodeIdx(t, g, "C")]
	if c != (a+b)/2 {
		t.Errorf("child centers under its parents: A=%d B=%d C=%d", a, b, c)
	}
}
