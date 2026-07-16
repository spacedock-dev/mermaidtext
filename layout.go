// ABOUTME: Flowchart layout engine: longest-path ranks, barycenter crossing
// ABOUTME: reduction, coordinate relaxation, placement plans, and box drawing.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"math"
	"sort"
)

// satSub subtracts with usize semantics: results clamp at zero.
func satSub(a, b int) int {
	if a < b {
		return 0
	}
	return a - b
}

// absDiff mirrors usize abs_diff.
func absDiff(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}

// trackSpan is one bus/lane occupancy interval: cross-axis span [s, e],
// endpoint node indices, and the owning edge index (the tuple sorted by
// assignTracks, mermaid.rs:2398).
type trackSpan struct {
	s, e     int
	from, to int
	edge     int
}

// trackSlot maps an edge index to its assigned track slot.
type trackSlot struct {
	edge, slot int
}

// assignTracks packs spans into parallel tracks greedily in full-tuple
// lexicographic order (mermaid.rs:2398). A span joins the first track whose
// every member is separated by at least a two-column gap or shares the same
// source or target node (merging buses may overlap).
func assignTracks(spans []trackSpan) ([]trackSlot, int) {
	sorted := append([]trackSpan(nil), spans...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.s != b.s {
			return a.s < b.s
		}
		if a.e != b.e {
			return a.e < b.e
		}
		if a.from != b.from {
			return a.from < b.from
		}
		if a.to != b.to {
			return a.to < b.to
		}
		return a.edge < b.edge
	})
	var tracks [][]trackSpan
	out := make([]trackSlot, 0, len(sorted))
	for _, sp := range sorted {
		slot := -1
		for ti, members := range tracks {
			compatible := true
			for _, m := range members {
				if !(m.e+2 <= sp.s || sp.e+2 <= m.s || m.from == sp.from || m.to == sp.to) {
					compatible = false
					break
				}
			}
			if compatible {
				slot = ti
				break
			}
		}
		if slot < 0 {
			tracks = append(tracks, nil)
			slot = len(tracks) - 1
		}
		tracks[slot] = append(tracks[slot], sp)
		out = append(out, trackSlot{edge: sp.edge, slot: slot})
	}
	return out, len(tracks)
}

// forwardAdjacency builds parent and child lists from forward edges
// (ranks[to] > ranks[from], self edges excluded) in edge insertion order,
// keeping duplicates so parallel edges weight barycenters (mermaid.rs:2431).
func forwardAdjacency(n int, edges []edge, ranks []int) (parents, children [][]int) {
	parents = make([][]int, n)
	children = make([][]int, n)
	for _, e := range edges {
		if e.from != e.to && ranks[e.to] > ranks[e.from] {
			parents[e.to] = append(parents[e.to], e.from)
			children[e.from] = append(children[e.from], e.to)
		}
	}
	return parents, children
}

// orderRanks reorders nodes within each rank to minimize edge crossings
// (Sugiyama-style barycenter sweeps): exactly eight alternating down/up
// passes sort each rank by the mean position of its forward neighbours,
// refreshing positions row by row within a sweep, and keep the ordering with
// strictly the fewest crossings (mermaid.rs:2426).
func orderRanks(byRank [][]int, edges []edge, ranks []int) {
	n := len(ranks)
	if len(byRank) < 2 || n < 3 {
		return
	}
	parents, children := forwardAdjacency(n, edges, ranks)

	pos := make([]int, n)
	setRow := func(row []int) {
		for i, v := range row {
			pos[v] = i
		}
	}
	for _, row := range byRank {
		setRow(row)
	}

	best := cloneRows(byRank)
	bestCrossings := countCrossings(edges, ranks, pos)
	if bestCrossings == 0 {
		return
	}

	for it := 0; it < 8; it++ {
		if it%2 == 0 {
			for _, row := range byRank[1:] {
				sortByBarycenter(row, parents, pos)
				setRow(row)
			}
		} else {
			last := len(byRank) - 1
			for ri := last - 1; ri >= 0; ri-- {
				sortByBarycenter(byRank[ri], children, pos)
				setRow(byRank[ri])
			}
		}
		crossings := countCrossings(edges, ranks, pos)
		if crossings < bestCrossings {
			bestCrossings = crossings
			best = cloneRows(byRank)
		}
		if bestCrossings == 0 {
			break
		}
	}

	for i := range byRank {
		byRank[i] = best[i]
	}
}

func cloneRows(rows [][]int) [][]int {
	out := make([][]int, len(rows))
	for i, row := range rows {
		out[i] = append([]int(nil), row...)
	}
	return out
}

// sortByBarycenter stably sorts a rank row by each node's mean neighbour
// position, keeping the current order for ties and for nodes without
// neighbours (mermaid.rs:2488). Keys are finite and non-negative, so a `<`
// comparator under a stable sort matches Rust's total_cmp ordering.
func sortByBarycenter(row []int, neigh [][]int, pos []int) {
	type keyed struct {
		key float64
		v   int
	}
	ks := make([]keyed, len(row))
	for i, v := range row {
		key := float64(pos[v])
		if len(neigh[v]) > 0 {
			sum := 0.0
			for _, u := range neigh[v] {
				sum += float64(pos[u])
			}
			key = sum / float64(len(neigh[v]))
		}
		ks[i] = keyed{key, v}
	}
	sort.SliceStable(ks, func(i, j int) bool { return ks[i].key < ks[j].key })
	for i := range row {
		row[i] = ks[i].v
	}
}

// countCrossings counts pairwise wire crossings among forward-adjacent edges
// sharing a source rank; shared endpoints never count (mermaid.rs:2506).
func countCrossings(edges []edge, ranks, pos []int) int {
	type adjEdge struct {
		rank, pf, pt int
	}
	var adjacent []adjEdge
	for _, e := range edges {
		if e.from != e.to && ranks[e.to] == ranks[e.from]+1 {
			adjacent = append(adjacent, adjEdge{ranks[e.from], pos[e.from], pos[e.to]})
		}
	}
	crossings := 0
	for i, a := range adjacent {
		for _, b := range adjacent[i+1:] {
			if a.rank == b.rank && ((a.pf < b.pf && a.pt > b.pt) || (a.pf > b.pf && a.pt < b.pt)) {
				crossings++
			}
		}
	}
	return crossings
}

// assignPositions assigns a center coordinate along the cross-axis to every
// node: rows pack from zero with sep separation, then exactly ten
// alternating top-down/bottom-up relaxation sweeps drift nodes toward the
// mean of their forward neighbours while keeping order and separation
// (mermaid.rs:2527). Final centers shift the minimum left edge to zero and
// round half away from zero, clamped at zero.
func assignPositions(byRank [][]int, size []int, sep int, edges []edge, ranks []int) []int {
	n := len(size)
	parents, children := forwardAdjacency(n, edges, ranks)

	pos := make([]float64, n)
	for _, row := range byRank {
		x := 0.0
		for _, v := range row {
			half := float64(size[v]) / 2.0
			x += half
			pos[v] = x
			x += half + float64(sep)
		}
	}

	for it := 0; it < 10; it++ {
		if it%2 == 0 {
			for _, row := range byRank {
				relaxRank(row, parents, pos, size, sep)
			}
		} else {
			for ri := len(byRank) - 1; ri >= 0; ri-- {
				relaxRank(byRank[ri], children, pos, size, sep)
			}
		}
	}

	minLeft := math.Inf(1)
	for v := 0; v < n; v++ {
		minLeft = math.Min(minLeft, pos[v]-float64(size[v])/2.0)
	}
	if math.IsInf(minLeft, 0) || math.IsNaN(minLeft) {
		minLeft = 0.0
	}
	out := make([]int, n)
	for v := 0; v < n; v++ {
		out[v] = int(math.Max(math.Round(pos[v]-minLeft), 0.0))
	}
	return out
}

// relaxRank runs the three-pass row relaxation (mermaid.rs:2576): a
// left-to-right max pass, a right-to-left min pass, averaging both, then a
// final forward clamp that alone guarantees order and separation.
func relaxRank(nodes []int, neigh [][]int, pos []float64, size []int, sep int) {
	n := len(nodes)
	if n == 0 {
		return
	}
	desired := make([]float64, n)
	for i, v := range nodes {
		if len(neigh[v]) == 0 {
			desired[i] = pos[v]
		} else {
			sum := 0.0
			for _, u := range neigh[v] {
				sum += pos[u]
			}
			desired[i] = sum / float64(len(neigh[v]))
		}
	}
	half := func(i int) float64 { return float64(size[nodes[i]]) / 2.0 }
	left := make([]float64, n)
	right := make([]float64, n)
	for i := 0; i < n; i++ {
		if i == 0 {
			left[i] = desired[i]
		} else {
			left[i] = math.Max(desired[i], left[i-1]+half(i-1)+float64(sep)+half(i))
		}
	}
	for i := n - 1; i >= 0; i-- {
		if i == n-1 {
			right[i] = desired[i]
		} else {
			right[i] = math.Min(desired[i], right[i+1]-half(i+1)-float64(sep)-half(i))
		}
	}
	for i := 0; i < n; i++ {
		pos[nodes[i]] = (left[i] + right[i]) / 2.0
	}
	for i := 1; i < n; i++ {
		minP := pos[nodes[i-1]] + half(i-1) + float64(sep) + half(i)
		if pos[nodes[i]] < minP {
			pos[nodes[i]] = minP
		}
	}
}

// computeRanks assigns longest-path ranks over a cycle-broken DAG
// (mermaid.rs:2945): DFS roots are indegree-zero nodes in index order, then
// all nodes, so cycle-only components start from their lowest index; back
// edges to gray nodes are dropped; ranks relax along reverse postorder.
func computeRanks(g *graph) []int {
	n := len(g.nodes)
	children := make([][]int, n)
	indeg := make([]int, n)
	for _, e := range g.edges {
		if e.from != e.to {
			children[e.from] = append(children[e.from], e.to)
			indeg[e.to]++
		}
	}

	color := make([]uint8, n)
	dag := make([][]int, n)
	order := make([]int, 0, n)

	for start := 0; start < n; start++ {
		if indeg[start] == 0 && color[start] == 0 {
			dfsDag(start, children, color, dag, &order)
		}
	}
	for start := 0; start < n; start++ {
		if color[start] == 0 {
			dfsDag(start, children, color, dag, &order)
		}
	}

	rank := make([]int, n)
	for oi := len(order) - 1; oi >= 0; oi-- {
		u := order[oi]
		for _, v := range dag[u] {
			rank[v] = max(rank[v], rank[u]+1)
		}
	}
	return rank
}

// dfsDag is an iterative DFS with white/gray/black coloring (mermaid.rs:2976):
// edges to gray nodes are back edges and dropped (cycle break); edges to
// black nodes are kept, duplicates included; nodes append to order in
// postorder. Children visit in edge insertion order.
func dfsDag(start int, children [][]int, color []uint8, dag [][]int, order *[]int) {
	type frame struct {
		node   int
		cursor int
	}
	stack := []frame{{start, 0}}
	color[start] = 1
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		u := f.node
		if f.cursor < len(children[u]) {
			v := children[u][f.cursor]
			f.cursor++
			if color[v] == 1 {
				continue
			}
			dag[u] = append(dag[u], v)
			if color[v] == 0 {
				color[v] = 1
				stack = append(stack, frame{v, 0})
			}
		} else {
			color[u] = 2
			*order = append(*order, u)
			stack = stack[:len(stack)-1]
		}
	}
}
