// ABOUTME: Tests for the flowchart/graph parser: headers, directions, node
// ABOUTME: shapes and labels, edge operators, heads, chains, and fan-out.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"testing"
)

// mustParseGraph parses src as a flowchart and fails the test on parse failure.
func mustParseGraph(t *testing.T, src string) *graph {
	t.Helper()
	g := parseGraph(src)
	if g == nil {
		t.Fatalf("parseGraph(%q) failed", src)
	}
	return g
}

// nodeIdx resolves a node id, failing the test when absent.
func nodeIdx(t *testing.T, g *graph, id string) int {
	t.Helper()
	i, ok := g.index[id]
	if !ok {
		t.Fatalf("node %q not found", id)
	}
	return i
}

// Ports parses_nodes_edges_and_direction (mermaid.rs:3656).
func TestParsesNodesEdgesAndDirection(t *testing.T) {
	g := mustParseGraph(t, "flowchart LR\n  A[Start] --> B[End]")
	if len(g.nodes) != 2 {
		t.Errorf("nodes = %d, want 2", len(g.nodes))
	}
	if len(g.edges) != 1 {
		t.Errorf("edges = %d, want 1", len(g.edges))
	}
	if g.nodes[0].label != "Start" {
		t.Errorf("nodes[0].label = %q", g.nodes[0].label)
	}
	if g.nodes[1].label != "End" {
		t.Errorf("nodes[1].label = %q", g.nodes[1].label)
	}
	if g.dir != dirRight {
		t.Errorf("dir = %d, want dirRight", g.dir)
	}
}

// Ports non_flowchart_returns_none_from_parse (mermaid.rs:3666).
func TestNonFlowchartReturnsNilFromParse(t *testing.T) {
	if g := parseGraph("sequenceDiagram\n  A->>B: hi"); g != nil {
		t.Error("parseGraph must reject other diagram headers")
	}
}

// Ports html_tags_are_stripped_from_labels (mermaid.rs:3671).
func TestHTMLTagsAreStrippedFromLabels(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A[\"<b>Bold</b> and <i>italic</i>\"] --> B")
	if g.nodes[0].label != "Bold and italic" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports br_tag_becomes_a_space (mermaid.rs:3677).
func TestBrTagBecomesASpaceInFlowchartLabel(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A[\"Line1<br/>Line2<br>Line3\"]")
	if g.nodes[0].label != "Line1 Line2 Line3" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports markdown_string_strips_bold_italic_and_code (mermaid.rs:3683).
func TestMarkdownStringStripsBoldItalicAndCode(t *testing.T) {
	g := mustParseGraph(t,
		"flowchart TD\n  A[\"`**Start** here`\"] --> B[\"`Save to **database**`\"]\n  B --> C[\"`**Done!**`\"]")
	if g.nodes[0].label != "Start here" {
		t.Errorf("nodes[0].label = %q", g.nodes[0].label)
	}
	if g.nodes[1].label != "Save to database" {
		t.Errorf("nodes[1].label = %q", g.nodes[1].label)
	}
	if g.nodes[2].label != "Done!" {
		t.Errorf("nodes[2].label = %q", g.nodes[2].label)
	}
}

// Ports markdown_string_preserves_snake_case_and_strips_inline_code (mermaid.rs:3694).
func TestMarkdownStringPreservesSnakeCaseAndStripsInlineCode(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A[\"`_italic_ uses `vocab_size` with __all__`\"]")
	if g.nodes[0].label != "italic uses vocab_size with all" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports markdown_string_edge_label_is_stripped (mermaid.rs:3701).
func TestMarkdownStringEdgeLabelIsStripped(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A -->|\"`**yes**`\"| B\n  A -->|\"`__no__`\"| C")
	if g.edges[0].label != "yes" {
		t.Errorf("edges[0].label = %q", g.edges[0].label)
	}
	if g.edges[1].label != "no" {
		t.Errorf("edges[1].label = %q", g.edges[1].label)
	}
}

// Ports plain_label_keeps_literal_text_and_underscores (mermaid.rs:3709).
func TestPlainLabelKeepsLiteralTextAndUnderscores(t *testing.T) {
	// Not a markdown string (no backtick wrapper): Mermaid renders it
	// literally, so brackets, snake_case, and any `*`/`_` must survive.
	g := mustParseGraph(t, "flowchart TD\n  A[\"[ 464, 3797 ] seq_len d_model\"]")
	if g.nodes[0].label != "[ 464, 3797 ] seq_len d_model" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports code_and_span_tags_are_stripped (mermaid.rs:3717).
func TestCodeAndSpanTagsAreStrippedInFlowchartLabel(t *testing.T) {
	g := mustParseGraph(t,
		"flowchart TD\n  A[\"<code>vocab_size</code> <span style=\\\"color:red\\\">x</span>\"]")
	if g.nodes[0].label != "vocab_size x" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports bare_angle_brackets_are_kept (mermaid.rs:3726).
func TestBareAngleBracketsAreKeptInFlowchartLabel(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A[\"a < b and c > d\"]")
	if g.nodes[0].label != "a < b and c > d" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports generic_types_are_not_stripped_as_html (mermaid.rs:3732).
func TestGenericTypesAreNotStrippedAsHTML(t *testing.T) {
	// `<String>` / `<i32>` / `<id>` look like tags but are not HTML
	// formatting tags, so they must survive (only b/i/code/span/… etc. and
	// <br> are stripped).
	g := mustParseGraph(t, "flowchart TD\n  A[\"Returns Vec<String>\"] --> B[\"Option<i32> for <id>\"]")
	if g.nodes[0].label != "Returns Vec<String>" {
		t.Errorf("nodes[0].label = %q", g.nodes[0].label)
	}
	if g.nodes[1].label != "Option<i32> for <id>" {
		t.Errorf("nodes[1].label = %q", g.nodes[1].label)
	}
}

// Ports quoted_label_with_inner_brackets_is_one_node (mermaid.rs:3827).
func TestQuotedLabelWithInnerBracketsIsOneNode(t *testing.T) {
	g := mustParseGraph(t,
		"flowchart TD\n  IDs[\"<b>Token IDs</b><br/>[ 464, 3797 ]<br/><i>indices</i>\"]")
	if len(g.nodes) != 1 {
		t.Errorf("nodes = %d, want 1 (inner brackets must not split the node)", len(g.nodes))
	}
	if len(g.edges) != 0 {
		t.Errorf("edges = %d, want 0 (no phantom edges from <br/> + brackets)", len(g.edges))
	}
	if g.nodes[0].label != "Token IDs [ 464, 3797 ] indices" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports unquoted_label_with_embedded_quote_closes_at_bracket (mermaid.rs:3838).
func TestUnquotedLabelWithEmbeddedQuoteClosesAtBracket(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A[5\" pipe] --> B[24\" display]")
	if len(g.nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(g.nodes))
	}
	if len(g.edges) != 1 {
		t.Errorf("edges = %d, want 1", len(g.edges))
	}
	if g.nodes[0].label != "5\" pipe" {
		t.Errorf("nodes[0].label = %q", g.nodes[0].label)
	}
	if g.nodes[1].label != "24\" display" {
		t.Errorf("nodes[1].label = %q", g.nodes[1].label)
	}
}

// Ports quoted_label_with_inner_parens_is_one_node (mermaid.rs:3847).
func TestQuotedLabelWithInnerParensIsOneNode(t *testing.T) {
	g := mustParseGraph(t, "flowchart TD\n  A[\"Tokenizer (BPE / WordPiece)\"] --> B[Done]")
	if len(g.nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(g.nodes))
	}
	if len(g.edges) != 1 {
		t.Errorf("edges = %d, want 1", len(g.edges))
	}
	if g.nodes[0].label != "Tokenizer (BPE / WordPiece)" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports inline_label_with_x_or_o_letters (mermaid.rs:3917).
func TestInlineLabelWithXOrOLetters(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A -- no exit --> B")
	if len(g.nodes) != 2 {
		t.Errorf("nodes = %d, want 2", len(g.nodes))
	}
	if len(g.edges) != 1 {
		t.Fatalf("edges = %d, want 1", len(g.edges))
	}
	if g.edges[0].label != "no exit" {
		t.Errorf("label = %q, want %q", g.edges[0].label, "no exit")
	}
}

// Ports inline_o_word_label_still_parses_as_label (mermaid.rs:5181).
func TestInlineOWordLabelStillParsesAsLabel(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A -- or else --> B")
	if len(g.nodes) != 2 {
		t.Errorf("nodes = %d, want 2", len(g.nodes))
	}
	if g.edges[0].label != "or else" {
		t.Errorf("label = %q, want %q", g.edges[0].label, "or else")
	}
}

// Ports semicolon_and_comment_survive_inside_quoted_label (mermaid.rs:4232).
func TestSemicolonAndCommentSurviveInsideQuotedLabel(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A[\"wait; 50%% done\"] --> B")
	if len(g.nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(g.nodes))
	}
	if g.nodes[0].label != "wait; 50%% done" {
		t.Errorf("label = %q", g.nodes[0].label)
	}
}

// Ports comment_outside_quotes_is_stripped (mermaid.rs:4239).
func TestCommentOutsideQuotesIsStripped(t *testing.T) {
	g := mustParseGraph(t, "graph TD %% main flow\n A --> B %% trailing\n %% full line\n")
	if len(g.nodes) != 2 {
		t.Errorf("nodes = %d, want 2", len(g.nodes))
	}
	if len(g.edges) != 1 {
		t.Errorf("edges = %d, want 1", len(g.edges))
	}
}

// Ports the parse half of fan_out_creates_cross_product_edges (mermaid.rs:4732);
// the rendered arrowhead count is asserted with the layout tests.
func TestFanOutCreatesCrossProductEdges(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A & B --> C & D")
	if len(g.nodes) != 4 {
		t.Errorf("nodes = %d, want 4", len(g.nodes))
	}
	if len(g.edges) != 4 {
		t.Fatalf("edges = %d, want 4", len(g.edges))
	}
	has := func(f, tt string) bool {
		fi, ti := nodeIdx(t, g, f), nodeIdx(t, g, tt)
		for _, e := range g.edges {
			if e.from == fi && e.to == ti {
				return true
			}
		}
		return false
	}
	if !has("A", "C") || !has("A", "D") || !has("B", "C") || !has("B", "D") {
		t.Errorf("fan-out must create the full cross product: %+v", g.edges)
	}
}

// Ports fan_out_in_chain (mermaid.rs:4744).
func TestFanOutInChain(t *testing.T) {
	g := mustParseGraph(t, "graph LR\n A & B --> C --> D")
	if len(g.edges) != 3 {
		t.Errorf("edges = %d, want 3", len(g.edges))
	}
}

// Ports fan_out_with_reversed_arrow (mermaid.rs:4750).
func TestFanOutWithReversedArrow(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A & B <-- C")
	if len(g.edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(g.edges))
	}
	ci := nodeIdx(t, g, "C")
	for i, e := range g.edges {
		if e.from != ci {
			t.Errorf("edges[%d].from = %d, want C (%d)", i, e.from, ci)
		}
		if e.headTo != headArrow {
			t.Errorf("edges[%d].headTo = %d, want headArrow", i, e.headTo)
		}
	}
}

// Ports left_endings_decorate_without_reversing (mermaid.rs:4771).
func TestLeftEndingsDecorateWithoutReversing(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A o-- B\n C x-- D")
	if g.edges[0].from != nodeIdx(t, g, "A") || g.edges[0].to != nodeIdx(t, g, "B") {
		t.Errorf("edge 0 must stay A -> B: %+v", g.edges[0])
	}
	if g.edges[0].headFrom != headCircle {
		t.Errorf("edges[0].headFrom = %d, want headCircle", g.edges[0].headFrom)
	}
	if g.edges[1].headFrom != headCross {
		t.Errorf("edges[1].headFrom = %d, want headCross", g.edges[1].headFrom)
	}
	if g.edges[0].headTo != headNone {
		t.Errorf("edges[0].headTo = %d, want headNone", g.edges[0].headTo)
	}
}

// Ports both_end_markers_parse (mermaid.rs:4802).
func TestBothEndMarkersParse(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A o--o B\n C x--x D")
	if g.edges[0].headFrom != headCircle || g.edges[0].headTo != headCircle {
		t.Errorf("edge 0 heads = %d/%d, want circle/circle", g.edges[0].headFrom, g.edges[0].headTo)
	}
	if g.edges[1].headFrom != headCross || g.edges[1].headTo != headCross {
		t.Errorf("edge 1 heads = %d/%d, want cross/cross", g.edges[1].headFrom, g.edges[1].headTo)
	}
	if len(g.nodes) != 4 {
		t.Errorf("nodes = %d, want 4", len(g.nodes))
	}
}

// Ports subgraph_groupless_path_unchanged (mermaid.rs:4726).
func TestSubgraphGrouplessPathUnchanged(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A --> B")
	if len(g.groups) != 0 {
		t.Errorf("groups = %d, want 0", len(g.groups))
	}
}

// Go-specific: direction tokens map exactly as upstream (mermaid.rs:200):
// LR/RL/BT recognized case-insensitively, everything else falls to Down.
func TestHeaderDirectionTokens(t *testing.T) {
	cases := []struct {
		src  string
		want dir
	}{
		{"graph LR\n A", dirRight},
		{"graph rl\n A", dirLeft},
		{"graph BT\n A", dirUp},
		{"graph TB\n A", dirDown},
		{"graph TD\n A", dirDown},
		{"graph\n A", dirDown},
		{"graph XX\n A", dirDown},
		{"FLOWCHART LR\n A", dirRight},
	}
	for _, c := range cases {
		g := mustParseGraph(t, c.src)
		if g.dir != c.want {
			t.Errorf("parseGraph(%q).dir = %d, want %d", c.src, g.dir, c.want)
		}
	}
}

// Go-specific: node shape brackets map to the three shapes (mermaid.rs:389).
func TestNodeShapeBrackets(t *testing.T) {
	cases := []struct {
		src   string
		shape shape
		label string
	}{
		{"graph TD\n A[rect]", shapeRect, "rect"},
		{"graph TD\n A[[subroutine]]", shapeRect, "subroutine"},
		{"graph TD\n A>asym]", shapeRect, "asym"},
		{"graph TD\n A(round)", shapeRound, "round"},
		{"graph TD\n A((circle))", shapeRound, "circle"},
		{"graph TD\n A([stadium])", shapeRound, "stadium"},
		{"graph TD\n A[(cylinder)]", shapeRound, "cylinder"},
		{"graph TD\n A{diamond}", shapeDiamond, "diamond"},
		{"graph TD\n A{{hexagon}}", shapeDiamond, "hexagon"},
		{"graph TD\n A", shapeRect, "A"},
	}
	for _, c := range cases {
		g := mustParseGraph(t, c.src)
		if g.nodes[0].shape != c.shape {
			t.Errorf("parseGraph(%q) shape = %d, want %d", c.src, g.nodes[0].shape, c.shape)
		}
		if g.nodes[0].label != c.label {
			t.Errorf("parseGraph(%q) label = %q, want %q", c.src, g.nodes[0].label, c.label)
		}
	}
}

// Go-specific: line kinds from the edge operator (mermaid.rs:711), including
// the inline-label form upgrading a solid op1 (mermaid.rs:701).
func TestEdgeLineKinds(t *testing.T) {
	cases := []struct {
		src  string
		want lineKind
	}{
		{"graph TD\n A --> B", lineSolid},
		{"graph TD\n A -.-> B", lineDotted},
		{"graph TD\n A ==> B", lineThick},
		{"graph TD\n A -- t --> B", lineSolid},
		{"graph TD\n A -. t .-> B", lineDotted},
		{"graph TD\n A -- t ==> B", lineThick},
	}
	for _, c := range cases {
		g := mustParseGraph(t, c.src)
		if g.edges[0].line != c.want {
			t.Errorf("parseGraph(%q) line = %d, want %d", c.src, g.edges[0].line, c.want)
		}
	}
}

// Go-specific: a node re-mentioned with a bracket overwrites label and shape;
// a bare mention leaves both untouched (mermaid.rs:160).
func TestNodeRementionOverwritesOnlyWithBracket(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A[First]\n A\n A --> B")
	if g.nodes[0].label != "First" {
		t.Errorf("bare re-mention must keep the label: %q", g.nodes[0].label)
	}
	g = mustParseGraph(t, "graph TD\n A[First]\n A(Second)")
	if g.nodes[0].label != "Second" || g.nodes[0].shape != shapeRound {
		t.Errorf("bracket re-mention must overwrite label and shape: %+v", g.nodes[0])
	}
	if len(g.nodes) != 1 {
		t.Errorf("re-mention must not create a node: %d", len(g.nodes))
	}
}

// Go-specific: statements that fail node parsing at position zero are
// silently ignored, the only lenient path (mermaid.rs:315).
func TestUnparseableStatementIsIgnored(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n ~~~\n A --> B")
	if len(g.nodes) != 2 || len(g.edges) != 1 {
		t.Errorf("nodes/edges = %d/%d, want 2/1", len(g.nodes), len(g.edges))
	}
}

// Go-specific: bidirectional arrows keep both heads without reversal
// (mermaid.rs:339 keeps left==Arrow && right==Arrow unreversed).
func TestBidirectionalParsesUnreversed(t *testing.T) {
	g := mustParseGraph(t, "graph TD\n A <--> B")
	e := g.edges[0]
	if e.from != nodeIdx(t, g, "A") || e.to != nodeIdx(t, g, "B") {
		t.Errorf("bidirectional edge must stay A -> B: %+v", e)
	}
	if e.headTo != headArrow || e.headFrom != headArrow {
		t.Errorf("heads = %d/%d, want arrow/arrow", e.headFrom, e.headTo)
	}
}

// Go-specific: skipped statement keywords do not abort or register nodes
// (mermaid.rs:246).
func TestSkippedStatementKeywords(t *testing.T) {
	g := mustParseGraph(t,
		"graph TD\n classDef x fill:#fff\n class A x\n style A fill:#fff\n linkStyle 0 stroke:red\n click A href\n direction LR\n A --> B")
	if len(g.nodes) != 2 {
		t.Errorf("nodes = %d, want 2", len(g.nodes))
	}
	if g.dir != dirDown {
		t.Errorf("direction statements are ignored; dir = %d, want dirDown", g.dir)
	}
}

// Repo issue #1: escaped newlines in quoted labels render as box rows and do
// not inflate the box width. Deliberate divergence from upstream
// (PORTING.md §7).
func TestFlowchartLabelEscapedNewlineRendersRows(t *testing.T) {
	src := "flowchart LR\n  A[\"First line\\nsecond line\"] --> B[Done]"
	art, ok := Render(src, Options{MaxWidth: 120})
	if !ok || art.Fallback {
		t.Fatalf("must render: ok=%v fallback=%v", ok, art.Fallback)
	}
	joined := strings.Join(art.PlainLines, "\n")
	if strings.Contains(joined, `\n`) {
		t.Fatalf("escape must not render literally:\n%s", joined)
	}
	if !strings.Contains(joined, "First line") || !strings.Contains(joined, "second line") {
		t.Fatalf("both label rows must render:\n%s", joined)
	}
	// Width follows the longest rendered row ("second line", 11 cols), not
	// the unsplit escape text: inner 11 + pads + borders = 15 columns.
	for _, line := range art.PlainLines {
		if strings.HasPrefix(line, "┌") && stringWidth(line) > 20 {
			t.Errorf("box top too wide (%d): %q", stringWidth(line), line)
		}
	}
}
