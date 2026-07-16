// ABOUTME: Tests for the state-diagram parser: transitions, chains, [*] markers,
// ABOUTME: aliases, stereotypes, descriptions, notes, direction, and caps.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"fmt"
	"strings"
	"testing"
)

func parseStateOK(t *testing.T, src string) *graph {
	t.Helper()
	g, ok := parseState(src)
	if !ok {
		t.Fatalf("parseState failed for %q", src)
	}
	return g
}

// lineIndex returns the index of the first line containing needle, failing
// the test when absent (mirrors upstream .position().unwrap()).
func lineIndex(t *testing.T, lines []string, needle string) int {
	t.Helper()
	for i, l := range lines {
		if strings.Contains(l, needle) {
			return i
		}
	}
	t.Fatalf("no line contains %q in:\n%s", needle, strings.Join(lines, "\n"))
	return -1
}

// lastLineIndex is lineIndex scanning from the end (upstream .rposition()).
func lastLineIndex(t *testing.T, lines []string, needle string) int {
	t.Helper()
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], needle) {
			return i
		}
	}
	t.Fatalf("no line contains %q in:\n%s", needle, strings.Join(lines, "\n"))
	return -1
}

// Ports state_diagram_renders_states_and_transitions (mermaid.rs:4841).
func TestStateDiagramRendersStatesAndTransitions(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n [*] --> Idle\n Idle --> Running: start\n Running --> [*]")
	for _, want := range []string{"Idle", "Running", "start", "▼"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if got := strings.Count(out, "●"); got != 2 {
		t.Errorf("distinct start and end markers: got %d ●:\n%s", got, out)
	}
	lines := strings.Split(out, "\n")
	firstDot := lineIndex(t, lines, "●")
	lastDot := lastLineIndex(t, lines, "●")
	idle := lineIndex(t, lines, "Idle")
	if !(firstDot < idle && idle < lastDot) {
		t.Errorf("marker rows must bracket Idle:\n%s", out)
	}
}

// Ports state_v1_header_renders (mermaid.rs:4861).
func TestStateV1HeaderRenders(t *testing.T) {
	out := plain(t, "stateDiagram\n A --> B")
	if !strings.Contains(out, "▼") {
		t.Errorf("%s", out)
	}
}

// Ports state_boxes_are_rounded (mermaid.rs:4867).
func TestStateBoxesAreRounded(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n A --> B")
	if !strings.Contains(out, "╭") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "┌") {
		t.Errorf("states render rounded:\n%s", out)
	}
}

// Ports state_alias_label_renders (mermaid.rs:4874).
func TestStateAliasLabelRenders(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n state \"Waiting for input\" as W\n W --> Done")
	if !strings.Contains(out, "Waiting for input") {
		t.Errorf("%s", out)
	}
}

// Ports state_choice_parses_as_diamond (mermaid.rs:4880).
func TestStateChoiceParsesAsDiamond(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n state c <<choice>>\n A --> c\n c --> B: yes\n c --> D: no")
	if g.nodes[g.index["c"]].shape != shapeDiamond {
		t.Error("choice stereotype must parse as Diamond")
	}
	if len(g.edges) != 3 {
		t.Errorf("edges = %d, want 3", len(g.edges))
	}
}

// Ports state_description_sets_label (mermaid.rs:4890).
func TestStateDescriptionSetsLabel(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n s2 : waits patiently\n A --> s2")
	if !strings.Contains(out, "waits patiently") {
		t.Errorf("%s", out)
	}
}

// Ports state_direction_lr (mermaid.rs:4896).
func TestStateDirectionLR(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n direction LR\n A --> B --> C")
	td := plain(t, "stateDiagram-v2\n A --> B")
	if strings.Count(out, "\n") > strings.Count(td, "\n")+2 {
		t.Errorf("LR stays flat:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	line := lines[lineIndex(t, lines, "A")]
	if !strings.Contains(line, "B") {
		t.Errorf("A and B share a row in LR:\n%s", out)
	}
}

// Ports state_composite_contents_render_flat (mermaid.rs:4908).
func TestStateCompositeContentsRenderFlat(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n state Active {\n A --> B\n }\n Active --> Done")
	for _, want := range []string{"Active", "A", "B", "Done"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

// Ports state_notes_are_skipped (mermaid.rs:4916).
func TestStateNotesAreSkipped(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n A --> B\n note right of A: inline note\n note left of B\n block text\n end note")
	if !strings.Contains(out, "▼") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "note") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "block text") {
		t.Errorf("%s", out)
	}
}

// Ports state_back_transition_uses_lane (mermaid.rs:4926).
func TestStateBackTransitionUsesLane(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n A --> B\n B --> C\n C --> B: retry")
	if !strings.Contains(out, "◄") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "retry") {
		t.Errorf("%s", out)
	}
}

// Ports state_unknown_statement_falls_back (mermaid.rs:4933).
func TestStateUnknownStatementFallsBack(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n A --> B\n some garbage line")
	if !strings.Contains(out, "mermaid: stateDiagram-v2") {
		t.Errorf("%s", out)
	}
}

// Ports state_over_cap_falls_back (mermaid.rs:4939).
func TestStateOverCapFallsBack(t *testing.T) {
	var src strings.Builder
	src.WriteString("stateDiagram-v2\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&src, " S%d --> S%d\n", i, i+1)
	}
	out := plain(t, src.String())
	if !strings.Contains(out, "mermaid: stateDiagram-v2") {
		t.Errorf("over-cap diagram must fall back")
	}
}

// Ports state_extra_dash_arrow_tolerated (mermaid.rs:4949).
func TestStateExtraDashArrowTolerated(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n A ---> B")
	if len(g.edges) != 1 {
		t.Errorf("edges = %d, want 1", len(g.edges))
	}
	if len(g.nodes) != 2 {
		t.Errorf("nodes = %d, want 2", len(g.nodes))
	}
}

// Ports state_description_preserves_choice_shape (mermaid.rs:4956).
func TestStateDescriptionPreservesChoiceShape(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n state c <<choice>>\n c : pick a path\n A --> c\n c --> B")
	if g.nodes[g.index["c"]].shape != shapeDiamond {
		t.Error("description must not reset the choice diamond")
	}
	if got := g.nodes[g.index["c"]].label; got != "pick a path" {
		t.Errorf("label = %q, want %q", got, "pick a path")
	}
	g2 := parseStateOK(t, "stateDiagram-v2\n state c <<choice>>\n state \"pick\" as c\n A --> c")
	if g2.nodes[g2.index["c"]].shape != shapeDiamond {
		t.Error("alias must not reset the choice diamond")
	}
	if got := g2.nodes[g2.index["c"]].label; got != "pick" {
		t.Errorf("label = %q, want %q", got, "pick")
	}
}

// Ports state_chained_transitions_parse_as_separate_edges (mermaid.rs:4971).
func TestStateChainedTransitionsParseAsSeparateEdges(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n A --> B --> C")
	if len(g.nodes) != 3 {
		t.Errorf("nodes = %d, want 3 distinct states", len(g.nodes))
	}
	if len(g.edges) != 2 {
		t.Errorf("edges = %d, want 2", len(g.edges))
	}
	for _, id := range []string{"B", "C"} {
		if _, ok := g.index[id]; !ok {
			t.Errorf("missing node %q", id)
		}
	}
	for _, n := range g.nodes {
		if strings.Contains(n.label, "-->") {
			t.Errorf("node label %q swallows the arrow", n.label)
		}
	}
	hasEdge := func(from, to string) bool {
		for _, e := range g.edges {
			if e.from == g.index[from] && e.to == g.index[to] {
				return true
			}
		}
		return false
	}
	if !hasEdge("A", "B") || !hasEdge("B", "C") {
		t.Error("chain must produce edges A→B and B→C")
	}
}

// Ports state_chain_with_markers_and_label (mermaid.rs:4995).
func TestStateChainWithMarkersAndLabel(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n [*] --> A --> B: done")
	if len(g.edges) != 2 {
		t.Errorf("edges = %d, want 2", len(g.edges))
	}
	labeled := false
	for _, e := range g.edges {
		if e.label == "done" {
			labeled = true
		}
	}
	if !labeled {
		t.Error("some edge must carry the label done")
	}
	out := plain(t, "stateDiagram-v2\n [*] --> A --> B: done")
	if !strings.Contains(out, "●") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "done") {
		t.Errorf("%s", out)
	}
}

// Ports state_dangling_chain_falls_back (mermaid.rs:5005).
func TestStateDanglingChainFallsBack(t *testing.T) {
	out := plain(t, "stateDiagram-v2\n A --> B -->")
	if !strings.Contains(out, "mermaid: stateDiagram-v2") {
		t.Errorf("%s", out)
	}
}

// Go-specific: successful renders report the stateDiagram family while the
// header token keeps naming fallback frames (PORTING.md section 7).
func TestStateDiagramTypeReported(t *testing.T) {
	art := renderAt(t, "stateDiagram-v2\n A --> B", 120)
	if art.Fallback || art.DiagramType != "stateDiagram" {
		t.Errorf("DiagramType = %q, Fallback = %v", art.DiagramType, art.Fallback)
	}
}

// Go-specific: `state "desc" as id` strips the literal "as" prefix without
// requiring whitespace after it, so "asfoo" aliases to "foo" (mermaid.rs:822
// uses a plain strip_prefix).
func TestStateAliasPrefixStripsWithoutWhitespace(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n state \"desc\" asfoo\n foo --> B")
	i, ok := g.index["foo"]
	if !ok {
		t.Fatal("alias without whitespace must strip the as prefix")
	}
	if g.nodes[i].label != "desc" {
		t.Errorf("label = %q, want %q", g.nodes[i].label, "desc")
	}
}

// Go-specific: a quoted description without any `as` remainder uses the label
// text itself as the id (mermaid.rs:824 unwrap_or(label)).
func TestStateAliasWithoutAsUsesLabelAsID(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n state \"desc\"\n desc --> B")
	if _, ok := g.index["desc"]; !ok {
		t.Fatal("quoted decl without as must register under the label text")
	}
}

// Go-specific: transition labels are entity-decoded but NOT clean_label'd
// (mermaid.rs:871). Quotes protect the entity's ';' from statement splitting
// and stay in the label — surviving quotes prove clean_label never ran.
func TestStateTransitionLabelDecodedNotCleaned(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n A --> B: \"go &lt;b&gt;\"")
	if len(g.edges) != 1 || g.edges[0].label != "\"go <b>\"" {
		t.Fatalf("label must decode entities without cleaning, got %+v", g.edges[0])
	}
}

// Ports the parse_state part of direct_push_sinks_decode_entities
// (mermaid.rs:3785): the quoted-decl node label, the `id : desc` label, and
// the transition label all decode HTML entities; quotes protect the entity's
// ';' from statement splitting.
func TestParseStateEntitySinks(t *testing.T) {
	g := parseStateOK(t,
		"stateDiagram-v2\n  state \"work &lt;job&gt;\" as J\n  Idle --> Run: \"on &lt;go&gt;\"\n  Run: \"d &lt;e&gt;\"")
	node := func(s string) bool {
		for _, n := range g.nodes {
			if strings.Contains(n.label, s) {
				return true
			}
		}
		return false
	}
	edge := func(s string) bool {
		for _, e := range g.edges {
			if strings.Contains(e.label, s) {
				return true
			}
		}
		return false
	}
	if !node("work <job>") || !node("d <e>") || !edge("on <go>") {
		t.Errorf("decoded sinks missing: nodes=%+v edges=%+v", g.nodes, g.edges)
	}
	if node("&lt;") || edge("&lt;") {
		t.Errorf("undecoded entity leaked: nodes=%+v edges=%+v", g.nodes, g.edges)
	}
}

// Go-specific: non-choice stereotypes stay Round and still set the label to
// the id (mermaid.rs:828-843).
func TestStateForkStereotypeStaysRound(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n state f <<fork>>\n a --> f")
	i, ok := g.index["f"]
	if !ok {
		t.Fatal("stereotyped state must register")
	}
	if g.nodes[i].shape != shapeRound {
		t.Error("only choice yields a diamond")
	}
	if g.nodes[i].label != "f" {
		t.Errorf("stereotyped decl sets label to the id, got %q", g.nodes[i].label)
	}
}

// Go-specific: trim_end_matches('-') on transition sides eats legitimate
// trailing dashes from ids (mermaid.rs:851 quirk, kept for parity).
func TestStateTrailingDashEatenFromID(t *testing.T) {
	g := parseStateOK(t, "stateDiagram-v2\n A- --> B")
	if _, ok := g.index["A"]; !ok {
		t.Fatal("trailing dash must be stripped from the from id")
	}
	if _, ok := g.index["A-"]; ok {
		t.Fatal("the dashed id must not register")
	}
}
