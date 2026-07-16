// ABOUTME: Tests for the flowchart layout engine: ranks, crossing reduction,
// ABOUTME: placement, orientation flips, size limits, and rendered geometry.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// lineContaining returns the index of the first line containing needle,
// failing the test when absent (mirrors upstream position().unwrap()).
func lineContaining(t *testing.T, lines []string, needle string) int {
	t.Helper()
	for i, l := range lines {
		if strings.Contains(l, needle) {
			return i
		}
	}
	t.Fatalf("no line contains %q:\n%s", needle, strings.Join(lines, "\n"))
	return -1
}

// indexIn returns the byte index of needle in s, failing when absent. The
// upstream tests compare Option<usize> where None < Some silently passes;
// the port asserts presence first (PORTING.md section 6).
func indexIn(t *testing.T, s, needle string) int {
	t.Helper()
	i := strings.Index(s, needle)
	if i < 0 {
		t.Fatalf("%q not found in %q", needle, s)
	}
	return i
}

func countRune(s string, r rune) int {
	return strings.Count(s, string(r))
}

func maxLineWidth(lines []string) int {
	m := 0
	for _, l := range lines {
		m = max(m, stringWidth(l))
	}
	return m
}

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

// Ports td_render_has_boxes_labels_and_arrow (mermaid.rs:3876).
func TestTDRenderHasBoxesLabelsAndArrow(t *testing.T) {
	out := plain(t, "graph TD\n A[Start] --> B[End]")
	if !strings.Contains(out, "Start") || !strings.Contains(out, "End") {
		t.Errorf("%s", out)
	}
	if !strings.ContainsRune(out, '┌') && !strings.ContainsRune(out, '╭') {
		t.Errorf("%s", out)
	}
	if !strings.ContainsRune(out, '▼') {
		t.Errorf("%s", out)
	}
}

// Ports edge_label_is_rendered (mermaid.rs:3885).
func TestEdgeLabelIsRendered(t *testing.T) {
	out := plain(t, "graph TD\n A-->|yes| B")
	if !strings.Contains(out, "yes") {
		t.Errorf("%s", out)
	}
}

// Ports lr_is_shorter_than_td_for_a_chain (mermaid.rs:3891).
func TestLRIsShorterThanTDForAChain(t *testing.T) {
	chain := "A --> B --> C --> D"
	td := len(renderAt(t, "graph TD\n "+chain, 120).PlainLines)
	lr := len(renderAt(t, "flowchart LR\n "+chain, 120).PlainLines)
	if lr >= td {
		t.Errorf("expected LR (%d) shorter than TD (%d)", lr, td)
	}
}

// Ports bt_flips_orientation (mermaid.rs:4036).
func TestBTFlipsOrientation(t *testing.T) {
	out := renderAt(t, "flowchart BT\n A[first] --> B[second] --> C[third]", 120).PlainLines
	if lineContaining(t, out, "third") >= lineContaining(t, out, "first") {
		t.Errorf("BT: 'third' should sit above 'first':\n%s", strings.Join(out, "\n"))
	}
}

// Ports rl_flips_orientation (mermaid.rs:4047).
func TestRLFlipsOrientation(t *testing.T) {
	out := renderAt(t, "flowchart RL\n A[first] --> B[second] --> C[third]", 120).PlainLines
	line := out[lineContaining(t, out, "first")]
	if indexIn(t, line, "third") >= indexIn(t, line, "first") {
		t.Errorf("RL: 'third' should sit left of 'first':\n%s", strings.Join(out, "\n"))
	}
}

// Ports chain_edges_are_straight (mermaid.rs:4067).
func TestChainEdgesAreStraight(t *testing.T) {
	out := renderAt(t, "graph TD\n A[aaaa] --> B[b] --> C[cccccccc]", 120).PlainLines
	for _, line := range out {
		if strings.ContainsRune(line, '└') && strings.ContainsRune(line, '┐') {
			t.Errorf("chain should not jog: %q", line)
		}
	}
}

// Ports deep_chain_within_caps_renders (mermaid.rs:4099).
func TestDeepChainWithinCapsRenders(t *testing.T) {
	var b strings.Builder
	b.WriteString("graph TD\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, " N%d --> N%d\n", i, i+1)
	}
	joined := strings.Join(renderAt(t, b.String(), 200).PlainLines, "\n")
	if !strings.Contains(joined, "N0") {
		t.Errorf("%s", joined)
	}
	if !strings.Contains(joined, "N100") {
		t.Errorf("%s", joined)
	}
	if !strings.ContainsRune(joined, '▼') {
		t.Errorf("%s", joined)
	}
}

// Ports merge_has_single_arrowhead (mermaid.rs:3942).
func TestMergeHasSingleArrowhead(t *testing.T) {
	out := plain(t, "graph TD\n A[aaa] --> D[ddddddd]\n B[bb] --> D\n C[ccccc] --> D")
	if got := countRune(out, '▼'); got != 1 {
		t.Errorf("merge edges share one arrowhead, got %d:\n%s", got, out)
	}
	if strings.Contains(out, "▼▼") {
		t.Errorf("must not stack arrowheads:\n%s", out)
	}
}

// Ports the render half of fan_out_creates_cross_product_edges
// (mermaid.rs:4740): merged heads at C and D leave exactly two arrows.
func TestFanOutRendersTwoArrowheads(t *testing.T) {
	out := plain(t, "graph TD\n A & B --> C & D")
	if got := countRune(out, '▼'); got != 2 {
		t.Errorf("arrowheads = %d, want 2:\n%s", got, out)
	}
}

// Ports skip_edge_routes_around_intermediate_boxes (mermaid.rs:4247).
func TestSkipEdgeRoutesAroundIntermediateBoxes(t *testing.T) {
	out := plain(t, "graph TD\n A --> B\n B --> C\n A --> C")
	if strings.ContainsRune(out, '┼') {
		t.Errorf("no border corruption:\n%s", out)
	}
	if !strings.ContainsRune(out, '◄') {
		t.Errorf("skip edge enters target from lane:\n%s", out)
	}
}

// Ports crossing_edges_render_untangled (mermaid.rs:4298).
func TestCrossingEdgesRenderUntangled(t *testing.T) {
	out := renderAt(t, "graph TD\n C[ccc]\n D[ddd]\n A --> D\n B --> C", 120).PlainLines
	var row string
	for _, l := range out {
		if strings.Contains(l, "ccc") && strings.Contains(l, "ddd") {
			row = l
			break
		}
	}
	if row == "" {
		t.Fatalf("no row contains both labels:\n%s", strings.Join(out, "\n"))
	}
	if indexIn(t, row, "ddd") >= indexIn(t, row, "ccc") {
		t.Errorf("children reorder under their parents:\n%s", strings.Join(out, "\n"))
	}
	if strings.ContainsRune(strings.Join(out, "\n"), '┼') {
		t.Errorf("%s", strings.Join(out, "\n"))
	}
}

// Ports unavoidable_crossing_gets_separate_bus_rows (mermaid.rs:4330).
func TestUnavoidableCrossingGetsSeparateBusRows(t *testing.T) {
	crossing := plain(t, "graph TD\n A --> D[ddd]\n A --> C[ccc]\n B --> C\n B --> D")
	parallel := plain(t, "graph TD\n A --> C[ccc]\n B --> D[ddd]")
	if !strings.ContainsRune(crossing, '┼') {
		t.Errorf("wire crossing renders:\n%s", crossing)
	}
	if got, want := len(sourceLines(crossing)), len(sourceLines(parallel))+1; got != want {
		t.Errorf("crossing pair claims one extra bus row: %d vs %d:\n%s", got, want, crossing)
	}
	if got := countRune(crossing, '▼'); got != 2 {
		t.Errorf("arrowheads = %d, want 2:\n%s", got, crossing)
	}
}

// Ports fan_out_keeps_single_bus_row (mermaid.rs:4347).
func TestFanOutKeepsSingleBusRow(t *testing.T) {
	out := plain(t, "graph TD\n A --> C[ccc]\n A --> D[ddd]")
	baseline := plain(t, "graph TD\n A --> C[ccc]")
	if got, want := len(sourceLines(out)), len(sourceLines(baseline)); got != want {
		t.Errorf("shared-source jogs share one bus row: %d vs %d:\n%s", got, want, out)
	}
	if strings.ContainsRune(out, '┼') {
		t.Errorf("%s", out)
	}
}

// Ports shared_target_back_edges_share_one_lane (mermaid.rs:4359).
func TestSharedTargetBackEdgesShareOneLane(t *testing.T) {
	two := renderAt(t, "graph TD\n A --> B\n B --> C\n B --> A\n C --> A", 120).PlainLines
	one := renderAt(t, "graph TD\n A --> B\n B --> C\n C --> A", 120).PlainLines
	if maxLineWidth(two) != maxLineWidth(one) {
		t.Errorf("shared-target back edges merge into one lane:\n%s", strings.Join(two, "\n"))
	}
	if got := countRune(strings.Join(two, "\n"), '◄'); got != 1 {
		t.Errorf("arrows = %d, want 1:\n%s", got, strings.Join(two, "\n"))
	}
}

// Ports distinct_back_edges_get_separate_lanes (mermaid.rs:4371).
func TestDistinctBackEdgesGetSeparateLanes(t *testing.T) {
	split := renderAt(t, "graph TD\n A --> B\n B --> C\n B --> A\n C --> B", 120).PlainLines
	single := renderAt(t, "graph TD\n A --> B\n B --> C\n C --> B", 120).PlainLines
	if got := countRune(strings.Join(split, "\n"), '◄'); got != 2 {
		t.Errorf("arrows = %d, want 2:\n%s", got, strings.Join(split, "\n"))
	}
	if maxLineWidth(split) <= maxLineWidth(single) {
		t.Errorf("overlapping unrelated back edges claim a second lane:\n%s", strings.Join(split, "\n"))
	}
}

// Ports long_label_wraps_without_truncation (mermaid.rs:3950).
func TestLongLabelWrapsWithoutTruncation(t *testing.T) {
	out := plain(t, "graph TD\n A[Check if the user has permission to access resource] --> B[Done]")
	if !strings.Contains(out, "permission") || !strings.Contains(out, "resource") {
		t.Errorf("%s", out)
	}
	if strings.ContainsRune(out, '…') {
		t.Errorf("should wrap, not truncate:\n%s", out)
	}
}

// Ports very_long_label_truncates_after_max_lines (mermaid.rs:3959).
func TestVeryLongLabelTruncatesAfterMaxLines(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("alpha ", 40))
	out := plain(t, fmt.Sprintf("graph TD\n A[%s] --> B[x]", long))
	if !strings.ContainsRune(out, '…') {
		t.Errorf("should truncate past max lines:\n%s", out)
	}
}

// Ports flowchart_long_identifier_breaks_on_boundary_not_mid_segment (mermaid.rs:3995).
func TestFlowchartLongIdentifierBreaksOnBoundaryNotMidSegment(t *testing.T) {
	out := plain(t, "graph TD\n A[mark_filter_restore_context] --> B[Done]")
	if !strings.Contains(out, "mark_filter_restore_") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "context") {
		t.Errorf("%s", out)
	}
}

// Ports entity_escaped_flowchart_label_decodes_in_box_art (mermaid.rs:3764).
func TestEntityEscapedFlowchartLabelDecodesInBoxArt(t *testing.T) {
	src := "flowchart LR\n  YAML[\"models-config/&lt;model&gt;/&lt;env&gt;.yaml\\nenterprise_api_config:\"]\n  PY[\"model_config_map.py\\nlanguage_model_dict_to_proto()\"]\n  YAML --> PY"
	g := mustParseGraph(t, src)
	if !strings.Contains(g.nodes[0].label, "models-config/<model>/<env>.yaml") {
		t.Errorf("label = %q", g.nodes[0].label)
	}
	art := plain(t, src)
	if !strings.Contains(art, "<model>") || !strings.Contains(art, "<env>") {
		t.Errorf("%s", art)
	}
	if strings.Contains(art, "&lt;") || strings.Contains(art, "&gt;") {
		t.Errorf("%s", art)
	}
}

// Ports diagram_with_html_labels_renders_without_tag_artifacts (mermaid.rs:3856).
func TestDiagramWithHTMLLabelsRendersWithoutTagArtifacts(t *testing.T) {
	src := "flowchart TD\n  IDs[\"<b>3. Token IDs</b><br/>[ 464, 3797 ]<br/><i>indices</i>\"] --> Out[\"<b>done</b>\"]"
	out := plain(t, src)
	if strings.Contains(out, "<b>") {
		t.Errorf("raw HTML tag leaked:\n%s", out)
	}
	if strings.Contains(out, "</") {
		t.Errorf("raw closing tag leaked:\n%s", out)
	}
	if strings.Contains(out, "br/") {
		t.Errorf("phantom br artifact leaked:\n%s", out)
	}
	if !strings.Contains(out, "Token IDs") {
		t.Errorf("label text missing:\n%s", out)
	}
}

// Ports wide_glyph_box_stays_aligned (mermaid.rs:3925).
func TestWideGlyphBoxStaysAligned(t *testing.T) {
	lines := renderAt(t, "graph TD\n A[日本語ab]", 120).PlainLines
	var widths []int
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			widths = append(widths, stringWidth(l))
		}
	}
	for i := 1; i < len(widths); i++ {
		if widths[i] != widths[0] {
			t.Fatalf("box rows must share one width: %v\n%s", widths, strings.Join(lines, "\n"))
		}
	}
	for _, l := range lines {
		if strings.ContainsRune(l, cont) {
			t.Errorf("sentinel leaked: %q", l)
		}
	}
}

// Ports adversarial_chain_falls_back (mermaid.rs:4078).
func TestAdversarialChainFallsBack(t *testing.T) {
	var b strings.Builder
	b.WriteString("graph TD\n")
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&b, " N%d --> N%d\n", i, i+1)
	}
	out := plain(t, b.String())
	if !strings.Contains(out, "mermaid: graph") {
		t.Errorf("expected fallback:\n%.400s", out)
	}
}

// Ports single_statement_chain_over_cap_falls_back (mermaid.rs:4088).
func TestSingleStatementChainOverCapFallsBack(t *testing.T) {
	var b strings.Builder
	b.WriteString("graph LR\n ")
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&b, "N%d-->", i)
	}
	b.WriteString("N10000")
	out := plain(t, b.String())
	if !strings.Contains(out, "mermaid: graph") {
		t.Errorf("expected fallback:\n%.400s", out)
	}
}

// Ports over_wide_diagram_falls_back (mermaid.rs:4128).
func TestOverWideDiagramFallsBack(t *testing.T) {
	src := "flowchart LR\n A[aaaaaaaaaaaaaaaaaaaa] --> B[bbbbbbbbbbbbbbbbbbbb] --> C[cccccccccccccccccccc]"
	out := renderAt(t, src, 40).PlainLines
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "mermaid: flowchart") {
		t.Errorf("expected fallback for over-wide diagram:\n%s", joined)
	}
	fits := renderAt(t, src, 120).PlainLines
	found := false
	for _, l := range fits {
		if strings.ContainsRune(l, '▶') {
			found = true
			break
		}
	}
	if !found {
		t.Error("same diagram should render when it fits")
	}
	if maxLineWidth(out) > len(src) {
		t.Errorf("fallback width bounded by source: %d > %d", maxLineWidth(out), len(src))
	}
}

// Ports too_wide_fallback_appends_hint_below_box (mermaid.rs:4146).
func TestTooWideFallbackAppendsHintBelowBox(t *testing.T) {
	src := "flowchart LR\n A[aaaaaaaaaaaaaaaaaaaa] --> B[bbbbbbbbbbbbbbbbbbbb] --> C[cccccccccccccccccccc]"
	out := renderAt(t, src, 40).PlainLines
	joined := strings.Join(out, "\n")

	if !strings.Contains(joined, "mermaid: flowchart") {
		t.Errorf("plain header:\n%s", joined)
	}
	if strings.Contains(joined, "(too wide)") {
		t.Errorf("header stays plain:\n%s", joined)
	}
	if !strings.Contains(joined, "flowchart LR") {
		t.Errorf("raw source kept:\n%s", joined)
	}

	bottom := lineContaining(t, out, "╰")
	note := lineContaining(t, out, "too wide")
	if note <= bottom {
		t.Errorf("note must be below the box:\n%s", joined)
	}
	if !strings.Contains(joined, "open the image") {
		t.Errorf("note points at the image:\n%s", joined)
	}
	if maxLineWidth(out) > 40 {
		t.Errorf("fits 40 cols:\n%s", joined)
	}
}

// Ports fitting_diagram_has_no_width_warning (mermaid.rs:4195).
func TestFittingDiagramHasNoWidthWarning(t *testing.T) {
	out := plain(t, "flowchart LR\n A[Start] --> B[End]")
	if strings.Contains(out, "too wide") {
		t.Errorf("fitting diagram must not warn:\n%s", out)
	}
	if strings.Contains(out, "mermaid: flowchart") {
		t.Errorf("should draw art, not box:\n%s", out)
	}
	if !strings.ContainsRune(out, '▶') {
		t.Errorf("should draw edges:\n%s", out)
	}
}

// Go-specific: an over-wide flowchart reports FallbackTooWide while a caps
// overflow reports FallbackUnsupported — the flowchart parser declines on
// parse failure so upstream dispatch order is preserved (PORTING.md section 7).
func TestFlowchartFallbackReasons(t *testing.T) {
	wide := renderAt(t, "flowchart LR\n A[aaaaaaaaaaaaaaaaaaaa] --> B[bbbbbbbbbbbbbbbbbbbb] --> C[cccccccccccccccccccc]", 40)
	if !wide.Fallback || wide.FallbackReason != FallbackTooWide {
		t.Errorf("over-wide: Fallback=%v reason=%d, want FallbackTooWide", wide.Fallback, wide.FallbackReason)
	}
	if wide.DiagramType != "flowchart" {
		t.Errorf("DiagramType = %q, want flowchart (source first word)", wide.DiagramType)
	}

	var b strings.Builder
	b.WriteString("graph TD\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, " N%d --> N%d\n", i, i+1)
	}
	capped := renderAt(t, b.String(), 120)
	if !capped.Fallback || capped.FallbackReason != FallbackUnsupported {
		t.Errorf("over-cap: Fallback=%v reason=%d, want FallbackUnsupported", capped.Fallback, capped.FallbackReason)
	}
}

// Go-specific: a diagram whose canvas exceeds maxCanvasCells reports
// FallbackOversize without the width hint (mermaid.rs:1889 -> :90).
func TestFlowchartCanvasCellsOversizeFallsBack(t *testing.T) {
	var b strings.Builder
	b.WriteString("graph TD\n")
	wide := strings.Repeat("a", 24)
	tall := wide + " " + wide + " " + wide + " " + wide
	for i := 0; i < 63; i++ {
		fmt.Fprintf(&b, " C%d[%s] --> C%d[%s]\n", i, tall, i+1, tall)
	}
	loop := strings.Repeat("x", 28)
	for i := 0; i < 63; i++ {
		fmt.Fprintf(&b, " B%d[%s] -->|%s| B%d\n", i, wide, loop, i)
	}
	src := b.String()
	if g := parseGraph(src); g == nil {
		t.Fatal("source must parse (127 nodes, 126 edges)")
	}
	art := renderAt(t, src, 0)
	if !art.Fallback || art.FallbackReason != FallbackOversize {
		t.Fatalf("Fallback=%v reason=%d, want FallbackOversize", art.Fallback, art.FallbackReason)
	}
	joined := strings.Join(art.PlainLines, "\n")
	if !strings.Contains(joined, "mermaid: graph") {
		t.Errorf("expected framed fallback:\n%.400s", joined)
	}
	if strings.Contains(joined, "too wide") {
		t.Errorf("cells overflow carries no width hint:\n%.400s", joined)
	}
}

// Go-specific: exceeding maxGroups fails the whole parse (mermaid.rs:228).
func TestFlowchartGroupCountOverCapFallsBack(t *testing.T) {
	var b strings.Builder
	b.WriteString("graph TD\n")
	for i := 0; i < 25; i++ {
		fmt.Fprintf(&b, " subgraph s%d\n A%d\n end\n", i, i)
	}
	out := plain(t, b.String())
	if !strings.Contains(out, "mermaid: graph") {
		t.Errorf("expected fallback:\n%.400s", out)
	}
}

// Go-specific: DiagramType reports the flowchart family on success.
func TestFlowchartDiagramTypeMetadata(t *testing.T) {
	art := renderAt(t, "graph TD\n A --> B", 120)
	if art.Fallback || art.FallbackReason != FallbackNone {
		t.Fatalf("unexpected fallback: %+v", art.FallbackReason)
	}
	if art.DiagramType != "flowchart" {
		t.Errorf("DiagramType = %q, want %q", art.DiagramType, "flowchart")
	}
}

// Go-specific: identical flowchart source renders byte-identically.
func TestFlowchartRenderDeterministic(t *testing.T) {
	src := "graph TD\n A[aaa] --> D[ddddddd]\n B[bb] --> D\n C[ccccc] --> D\n D --> A\n subgraph s [S]\n E --> F\n end\n D --> E"
	a := renderAt(t, src, 120)
	b := renderAt(t, src, 120)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("renders differ:\n%s\n---\n%s",
			strings.Join(a.PlainLines, "\n"), strings.Join(b.PlainLines, "\n"))
	}
}

// Go-specific: the width check is exact — canvas_w > max_width falls back
// (mermaid.rs:1884), so the natural width renders and one column less does
// not; height is never checked against the cap.
func TestFlowchartWidthBoundary(t *testing.T) {
	src := "flowchart LR\n A[Start] --> B{Approve?} -->|yes| C[Ship]"
	natural := maxLineWidth(renderAt(t, src, 0).PlainLines)
	at := renderAt(t, src, natural)
	if at.Fallback {
		t.Errorf("width == canvas width must render art:\n%s", strings.Join(at.PlainLines, "\n"))
	}
	above := renderAt(t, src, natural+1)
	if above.Fallback {
		t.Errorf("width above canvas width must render art")
	}
	below := renderAt(t, src, natural-1)
	if !below.Fallback || below.FallbackReason != FallbackTooWide {
		t.Errorf("width below canvas width must fall back too-wide: %+v", below.FallbackReason)
	}
}

// Go-specific: hostile or truncated flowchart-shaped input never panics and
// always yields visible output with the span/plain invariant intact.
func TestFlowchartHostileInputsNeverPanic(t *testing.T) {
	srcs := []string{
		"graph TD\n A[",
		"graph TD\n A[\"unterminated",
		"graph LR\n A --> ",
		"graph TD\n --> B",
		"graph TD\n subgraph\n end",
		"graph TD\n end\n end\n A --> B",
		"graph TD\n A & --> B",
		"graph TD\n A ((x)) --> B",
		"graph TD\n A(((x))) --> B",
		"graph TD\n A -->|unclosed B",
		"graph TD\n A <--> A",
		"graph BT\n A --> A",
		"flowchart RL\n A -->|label| A\n A --> B",
		"graph\nA;;;B",
		"graph TD\n 日本語 --> ゑ[日本語ラベル]",
	}
	for _, src := range srcs {
		for _, width := range []int{0, 10, 120} {
			art, ok := Render(src, Options{MaxWidth: width})
			if !ok {
				t.Errorf("Render(%q, %d) must produce art", src, width)
				continue
			}
			assertSpanPlainParity(t, art)
			if len(art.PlainLines) == 0 {
				t.Errorf("Render(%q, %d) produced no lines", src, width)
			}
		}
	}
}

// Go-specific: a fully blank canvas row keeps an empty styled line so the
// span/plain invariant holds (PORTING.md section 7; upstream emits a
// full-width space span while the plain line trims to "").
func TestCanvasArtBlankRowsHaveEmptySpans(t *testing.T) {
	c := newCanvas(3, 2)
	c.set(0, 0, 'x', clsText)
	art := canvasArt(c)
	if len(art.PlainLines) != 2 || art.PlainLines[1] != "" {
		t.Fatalf("PlainLines = %q", art.PlainLines)
	}
	if len(art.Lines[1]) != 0 {
		t.Errorf("blank row must have no spans: %+v", art.Lines[1])
	}
	assertSpanPlainParity(t, art)
}
