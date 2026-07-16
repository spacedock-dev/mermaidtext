// ABOUTME: Tests for edge routing: arrowheads and end markers, line styles,
// ABOUTME: self loops, back-edge lanes, and orientation-flipped glyphs.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"testing"
)

// Ports undirected_piped_label_has_no_arrowhead (mermaid.rs:4057).
func TestUndirectedPipedLabelHasNoArrowhead(t *testing.T) {
	out := plain(t, "graph TD\n A ---|maybe| B")
	if !strings.Contains(out, "maybe") {
		t.Errorf("%s", out)
	}
	if strings.ContainsRune(out, '▼') {
		t.Errorf("undirected link should not draw an arrow:\n%s", out)
	}
}

// Ports bidirectional_link_draws_both_arrowheads (mermaid.rs:4209).
func TestBidirectionalLinkDrawsBothArrowheads(t *testing.T) {
	lr := plain(t, "flowchart LR\n A <--> B")
	if !strings.ContainsRune(lr, '◄') || !strings.ContainsRune(lr, '▶') {
		t.Errorf("%s", lr)
	}
	td := plain(t, "graph TD\n A <--> B")
	if !strings.ContainsRune(td, '▲') || !strings.ContainsRune(td, '▼') {
		t.Errorf("%s", td)
	}
}

// Ports reversed_arrow_swaps_edge_direction (mermaid.rs:4217).
func TestReversedArrowSwapsEdgeDirection(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A <-- B")
	if len(g.edges) != 1 {
		t.Fatalf("edges = %d, want 1", len(g.edges))
	}
	if g.edges[0].from != nodeIdx(t, g, "B") || g.edges[0].to != nodeIdx(t, g, "A") {
		t.Errorf("<-- must store B -> A: %+v", g.edges[0])
	}
	if g.edges[0].headTo != headArrow {
		t.Errorf("headTo = %d, want headArrow", g.edges[0].headTo)
	}
	if g.edges[0].headFrom != headNone {
		t.Errorf("headFrom = %d, want headNone", g.edges[0].headFrom)
	}
	out := renderAt(t, "graph TD\n A <-- B", 120).PlainLines
	if lineContaining(t, out, "B") >= lineContaining(t, out, "A") {
		t.Errorf("B should rank above A:\n%s", strings.Join(out, "\n"))
	}
}

// Ports circle_and_cross_endings_create_no_phantom_nodes (mermaid.rs:4759).
func TestCircleAndCrossEndingsCreateNoPhantomNodes(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A --o B\n C --x D")
	if len(g.nodes) != 4 {
		t.Errorf("nodes = %d, want 4 (no phantom o/x nodes)", len(g.nodes))
	}
	if _, ok := g.index["o"]; ok {
		t.Error("phantom node o")
	}
	if _, ok := g.index["x"]; ok {
		t.Error("phantom node x")
	}
	if g.edges[0].headTo != headCircle {
		t.Errorf("edges[0].headTo = %d, want headCircle", g.edges[0].headTo)
	}
	if g.edges[1].headTo != headCross {
		t.Errorf("edges[1].headTo = %d, want headCross", g.edges[1].headTo)
	}
	out := plain(t, "graph TD\n A --o B")
	if !strings.ContainsRune(out, 'o') {
		t.Errorf("circle head rendered:\n%s", out)
	}
}

// Ports reversed_arrow_with_end_marker_swaps_direction (mermaid.rs:4782).
func TestReversedArrowWithEndMarkerSwapsDirection(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A <--o B\n C <--x D")
	if g.edges[0].from != nodeIdx(t, g, "B") || g.edges[0].to != nodeIdx(t, g, "A") {
		t.Errorf("edge 0 must store B -> A: %+v", g.edges[0])
	}
	if g.edges[0].headTo != headArrow || g.edges[0].headFrom != headCircle {
		t.Errorf("edge 0 heads = %d/%d, want circle/arrow", g.edges[0].headFrom, g.edges[0].headTo)
	}
	if g.edges[1].from != nodeIdx(t, g, "D") || g.edges[1].to != nodeIdx(t, g, "C") {
		t.Errorf("edge 1 must store D -> C: %+v", g.edges[1])
	}
	if g.edges[1].headFrom != headCross {
		t.Errorf("edge 1 headFrom = %d, want headCross", g.edges[1].headFrom)
	}
	out := renderAt(t, "graph TD\n A <--o B", 120).PlainLines
	if lineContaining(t, out, "B") >= lineContaining(t, out, "A") {
		t.Errorf("ranks match plain <-- reversal:\n%s", strings.Join(out, "\n"))
	}
}

// Ports dotted_and_thick_lines_render_distinctly (mermaid.rs:4812).
func TestDottedAndThickLinesRenderDistinctly(t *testing.T) {
	dotted := plain(t, "graph TD\n A -.-> B")
	if !strings.ContainsRune(dotted, '╎') {
		t.Errorf("dotted vertical:\n%s", dotted)
	}
	thick := plain(t, "graph TD\n A ==> B")
	if !strings.ContainsRune(thick, '┃') {
		t.Errorf("thick vertical:\n%s", thick)
	}
	solid := plain(t, "graph TD\n A --> B")
	if strings.ContainsRune(solid, '╎') || strings.ContainsRune(solid, '┃') {
		t.Errorf("solid unchanged:\n%s", solid)
	}
}

// Ports dotted_label_form_renders_dashed (mermaid.rs:4825).
func TestDottedLabelFormRendersDashed(t *testing.T) {
	out := plain(t, "graph LR\n A -. maybe .-> B")
	if !strings.ContainsRune(out, '╌') {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "maybe") {
		t.Errorf("%s", out)
	}
}

// Ports thick_jog_uses_thick_corners (mermaid.rs:4832).
func TestThickJogUsesThickCorners(t *testing.T) {
	out := plain(t, "graph TD\n A[aaaaaaa] ==> B\n A ==> C[ccccccc]")
	if !strings.ContainsRune(out, '┏') && !strings.ContainsRune(out, '┓') && !strings.ContainsRune(out, '┳') {
		t.Errorf("thick corners on jog:\n%s", out)
	}
}

// Ports mixed_solid_and_dotted_bus_stays_light (mermaid.rs:5130).
func TestMixedSolidAndDottedBusStaysLight(t *testing.T) {
	out := plain(t, "graph TD\n A --> C\n B -.-> C")
	if !strings.ContainsRune(out, '╌') {
		t.Errorf("dotted branch survives:\n%s", out)
	}
	if !strings.ContainsRune(out, '─') {
		t.Errorf("solid branch survives:\n%s", out)
	}
	if !strings.ContainsRune(out, '┬') {
		t.Errorf("shared merge cell stays light:\n%s", out)
	}
}

// Ports box_borders_stay_light_next_to_styled_edges (mermaid.rs:5138).
func TestBoxBordersStayLightNextToStyledEdges(t *testing.T) {
	out := plain(t, "graph TD\n A ==> B")
	if !strings.ContainsRune(out, '┌') || !strings.ContainsRune(out, '└') {
		t.Errorf("%s", out)
	}
	if strings.ContainsRune(out, '┏') {
		t.Errorf("borders not restyled:\n%s", out)
	}
}

// Ports self_loop_renders_below_box (mermaid.rs:5145).
func TestSelfLoopRendersBelowBox(t *testing.T) {
	out := plain(t, "graph TD\n A --> A")
	if !strings.ContainsRune(out, '╰') || !strings.ContainsRune(out, '╯') {
		t.Errorf("%s", out)
	}
	if !strings.ContainsRune(out, '▲') {
		t.Errorf("loop returns into the box:\n%s", out)
	}
}

// Ports self_loop_label_renders (mermaid.rs:5152).
func TestSelfLoopLabelRenders(t *testing.T) {
	out := plain(t, "graph TD\n A -->|again| A")
	if !strings.Contains(out, "again") {
		t.Errorf("%s", out)
	}
}

// Ports self_loop_coexists_with_forward_edge (mermaid.rs:5158).
func TestSelfLoopCoexistsWithForwardEdge(t *testing.T) {
	out := plain(t, "graph TD\n A --> A\n A --> B")
	if !strings.ContainsRune(out, '▲') {
		t.Errorf("%s", out)
	}
	if !strings.ContainsRune(out, '▼') {
		t.Errorf("%s", out)
	}
	if !strings.ContainsRune(out, 'B') {
		t.Errorf("%s", out)
	}
	if strings.ContainsRune(out, '┼') {
		t.Errorf("%s", out)
	}
}

// Ports self_loop_flips_with_bt (mermaid.rs:5167).
func TestSelfLoopFlipsWithBT(t *testing.T) {
	out := plain(t, "flowchart BT\n A --> A\n A --> B")
	if !strings.ContainsRune(out, '▼') {
		t.Errorf("flipped loop head points down:\n%s", out)
	}
	if !strings.ContainsRune(out, '╭') && !strings.ContainsRune(out, '╮') {
		t.Errorf("%s", out)
	}
}

// Ports self_loop_in_lr (mermaid.rs:5174).
func TestSelfLoopInLR(t *testing.T) {
	out := plain(t, "flowchart LR\n A --> A\n A --> B")
	if !strings.ContainsRune(out, '▲') {
		t.Errorf("%s", out)
	}
	if !strings.ContainsRune(out, '▶') {
		t.Errorf("%s", out)
	}
}

// Go-specific: the head glyph table (mermaid.rs:2793), including the hollow
// triangle twins used by class diagrams.
func TestHeadGlyphTable(t *testing.T) {
	cases := []struct {
		h     head
		arrow rune
		want  rune
	}{
		{headCircle, '▼', 'o'},
		{headCross, '▼', '×'},
		{headDiamondFill, '▼', '◆'},
		{headDiamondOpen, '▼', '◇'},
		{headTriangle, '▼', '▽'},
		{headTriangle, '▲', '△'},
		{headTriangle, '◄', '◁'},
		{headTriangle, '▶', '▷'},
		{headTriangle, '?', '?'},
		{headArrow, '▼', '▼'},
		{headNone, '▶', '▶'},
	}
	for _, c := range cases {
		if got := headGlyph(c.h, c.arrow); got != c.want {
			t.Errorf("headGlyph(%d, %q) = %q, want %q", c.h, c.arrow, got, c.want)
		}
	}
}

// Go-specific: a self loop keeps dotted/thick glyphs (mermaid.rs:2817
// chooses the glyph set from the edge line kind). The wide label gives the
// loop a horizontal run below the box.
func TestSelfLoopLineKindGlyphs(t *testing.T) {
	dotted := plain(t, "graph TD\n A[wide loop box] -.-> A\n A --> B")
	if !strings.ContainsRune(dotted, '╎') || !strings.ContainsRune(dotted, '╌') {
		t.Errorf("dotted loop glyphs:\n%s", dotted)
	}
	thick := plain(t, "graph TD\n A[wide loop box] ==> A\n A --> B")
	if !strings.ContainsRune(thick, '┗') || !strings.ContainsRune(thick, '┛') ||
		!strings.ContainsRune(thick, '━') {
		t.Errorf("thick loop glyphs:\n%s", thick)
	}
}
