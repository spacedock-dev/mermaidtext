// ABOUTME: Tests for the ER-diagram parser: cardinality operators, entity
// ABOUTME: declarations and aliases, attribute blocks, and relationship labels.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"fmt"
	"strings"
	"testing"
)

func parseEROK(t *testing.T, src string) (*graph, []classInfo) {
	t.Helper()
	g, infos, ok := parseER(src)
	if !ok {
		t.Fatalf("parseER failed for %q", src)
	}
	return g, infos
}

// Ports er_renders_entities_and_relationship_labels (mermaid.rs:4531).
func TestERRendersEntitiesAndRelationshipLabels(t *testing.T) {
	out := plain(t, "erDiagram\n CUSTOMER ||--o{ ORDER : places\n CUSTOMER {\n string name PK \"full name\"\n int custNumber\n }")
	for _, want := range []string{"CUSTOMER", "ORDER", "string name PK"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "full name") {
		t.Errorf("attribute comments dropped:\n%s", out)
	}
	if !strings.Contains(out, "1 places 0..*") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "├") {
		t.Errorf("attribute compartment rule:\n%s", out)
	}
}

// Ports er_cardinality_map (mermaid.rs:4547).
func TestERCardinalityMap(t *testing.T) {
	cases := []struct{ op, l, r string }{
		{"||--||", "1", "1"},
		{"|o--o|", "0..1", "0..1"},
		{"}o--o{", "0..*", "0..*"},
		{"}|--|{", "1..*", "1..*"},
		{"||--o{", "1", "0..*"},
	}
	for _, c := range cases {
		cl, cr, line, ok := parseEROp(c.op)
		if !ok {
			t.Fatalf("parseEROp(%q) failed", c.op)
		}
		if cl != c.l || cr != c.r {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.op, cl, cr, c.l, c.r)
		}
		if line != lineSolid {
			t.Errorf("%s: line = %v, want Solid", c.op, line)
		}
	}
	if _, _, line, ok := parseEROp("||..o{"); !ok || line != lineDotted {
		t.Error("||..o{ must parse Dotted")
	}
	if _, _, _, ok := parseEROp("||==o{"); ok {
		t.Error("||==o{ must not parse")
	}
	if _, _, _, ok := parseEROp("garbage"); ok {
		t.Error("garbage must not parse")
	}
}

// Ports er_non_identifying_renders_dotted (mermaid.rs:4566).
func TestERNonIdentifyingRendersDotted(t *testing.T) {
	out := plain(t, "erDiagram\n A ||..o{ B : uses")
	if !strings.Contains(out, "╎") && !strings.Contains(out, "╌") {
		t.Errorf("%s", out)
	}
}

// Ports er_relationships_have_no_arrowheads (mermaid.rs:4572).
func TestERRelationshipsHaveNoArrowheads(t *testing.T) {
	out := plain(t, "erDiagram\n A ||--o{ B : has")
	for _, glyph := range []string{"▼", "▲", "◄", "▶", "△", "◆", "◇"} {
		if strings.Contains(out, glyph) {
			t.Errorf("%s in:\n%s", glyph, out)
		}
	}
}

// Ports er_entity_alias_label (mermaid.rs:4580).
func TestEREntityAliasLabel(t *testing.T) {
	out := plain(t, "erDiagram\n p[Person] ||--o{ a[\"Bank Account\"] : owns")
	if !strings.Contains(out, "Person") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "Bank Account") {
		t.Errorf("%s", out)
	}
}

// Ports er_unquoted_label_and_bare_entity_decl (mermaid.rs:4587).
func TestERUnquotedLabelAndBareEntityDecl(t *testing.T) {
	g, _ := parseEROK(t, "erDiagram\n LONER\n A ||--|| B : linked")
	if len(g.nodes) != 3 {
		t.Errorf("nodes = %d, want 3 (bare entity declaration counts)", len(g.nodes))
	}
	out := plain(t, "erDiagram\n LONER\n A ||--|| B : linked")
	if !strings.Contains(out, "LONER") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "1 linked 1") {
		t.Errorf("%s", out)
	}
}

// Ports er_attribute_cap_ellipsis (mermaid.rs:4598).
func TestERAttributeCapEllipsis(t *testing.T) {
	var src strings.Builder
	src.WriteString("erDiagram\n BIG {\n")
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&src, " int f%d\n", i)
	}
	src.WriteString(" }\n BIG ||--|| OTHER : x")
	out := plain(t, src.String())
	if !strings.Contains(out, "int f7") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "int f9") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "…") {
		t.Errorf("%s", out)
	}
}

// Ports er_unknown_statement_falls_back (mermaid.rs:4611).
func TestERUnknownStatementFallsBack(t *testing.T) {
	out := plain(t, "erDiagram\n A ||--|| B : ok\n utter nonsense statement")
	if !strings.Contains(out, "mermaid: erDiagram") {
		t.Errorf("%s", out)
	}
}

// Go-specific: successful renders report the erDiagram family.
func TestERDiagramTypeReported(t *testing.T) {
	art := renderAt(t, "erDiagram\n A ||--|| B : x", 120)
	if art.Fallback || art.DiagramType != "erDiagram" {
		t.Errorf("DiagramType = %q, Fallback = %v", art.DiagramType, art.Fallback)
	}
}

// Go-specific: the relationship part must be exactly 3 whitespace tokens, so
// an aliased entity containing spaces breaks the diagram (mermaid.rs:1238).
func TestERAliasedEntityWithSpacesAborts(t *testing.T) {
	if _, _, ok := parseER("erDiagram\n C[\"The customer\"] ||--o{ X : y"); ok {
		t.Fatal("aliased entity with spaces on a relationship line must fail")
	}
	out := plain(t, "erDiagram\n C[\"The customer\"] ||--o{ X : y")
	if !strings.Contains(out, "mermaid: erDiagram") {
		t.Errorf("%s", out)
	}
}

// Go-specific: ER relationship labels go through clean_label — surrounding
// quotes stripped and entities decoded — unlike class relation labels which
// only decode (mermaid.rs:1247 vs mermaid.rs:1131).
func TestERLabelIsCleaned(t *testing.T) {
	g, _ := parseEROK(t, "erDiagram\n A ||--|| B : \"q&lt;x&gt;\"")
	if g.edges[0].label != "1 q<x> 1" {
		t.Errorf("label = %q, want %q", g.edges[0].label, "1 q<x> 1")
	}
}

// Go-specific: parse_er_op requires exactly six ASCII bytes; a six-byte token
// with a multibyte rune is rejected (mermaid.rs:1311).
func TestEROpRequiresSixASCIIBytes(t *testing.T) {
	if _, _, _, ok := parseEROp("||--é"); ok || len("||--é") != 6 {
		if len("||--é") != 6 {
			t.Fatal("test needle must be exactly six bytes")
		}
		t.Error("non-ASCII six-byte token must not parse")
	}
	if _, _, _, ok := parseEROp("||--||x"); ok {
		t.Error("seven-byte token must not parse")
	}
	if _, _, _, ok := parseEROp("||--|"); ok {
		t.Error("five-byte token must not parse")
	}
}

// Go-specific: a new aliased entity registers Round via node_label while a
// plain entity registers Rect (mermaid.rs:1286-1295 quirk).
func TestERAliasedEntityShapeRound(t *testing.T) {
	g, _ := parseEROK(t, "erDiagram\n p[Person] ||--o{ ORDER : owns")
	if g.nodes[g.index["p"]].shape != shapeRound {
		t.Error("aliased entity must register Round")
	}
	if g.nodes[g.index["ORDER"]].shape != shapeRect {
		t.Error("plain entity must register Rect")
	}
}

// Go-specific: attribute tokens join single-spaced, and the first token
// starting with a quote drops the rest of the line (mermaid.rs:1332).
func TestERAttributeJoinAndComment(t *testing.T) {
	var info classInfo
	pushERAttribute(&info, "  string   name \t PK  \"full name\" trailing")
	if len(info.attrs) != 1 || info.attrs[0] != "string name PK" {
		t.Fatalf("attrs = %v, want [string name PK]", info.attrs)
	}
	pushERAttribute(&info, "\"pure comment\"")
	if len(info.attrs) != 1 {
		t.Fatalf("comment-only line must be a no-op: %v", info.attrs)
	}
}

// Ports the push_er_attribute part of direct_push_sinks_decode_entities
// (mermaid.rs:3823): attribute text decodes named entities into attrs.
func TestERAttributeDecodesEntities(t *testing.T) {
	var info classInfo
	pushERAttribute(&info, "string &lt;pk&gt;")
	if len(info.attrs) != 1 || info.attrs[0] != "string <pk>" {
		t.Fatalf("attrs = %v, want [string <pk>]", info.attrs)
	}
}

// Go-specific: there is no ER direction statement — `direction LR` parses as
// neither relationship nor single-token entity, failing the diagram
// (documented known-unsupported, PORTING.md section 2).
func TestERDirectionStatementAborts(t *testing.T) {
	if _, _, ok := parseER("erDiagram\n direction LR\n A ||--|| B : x"); ok {
		t.Fatal("direction must fail an ER diagram")
	}
}
