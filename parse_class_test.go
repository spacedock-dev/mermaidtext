// ABOUTME: Tests for the class-diagram parser and renderer: relation operators,
// ABOUTME: compartments, members, annotations, generics, cardinalities, caps.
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

func parseClassOK(t *testing.T, src string) (*graph, []classInfo) {
	t.Helper()
	g, infos, ok := parseClass(src)
	if !ok {
		t.Fatalf("parseClass failed for %q", src)
	}
	return g, infos
}

// The operator table must match upstream exactly: same strings, same order,
// same heads and line kinds (mermaid.rs:927). Matching is leftmost position
// first with table order breaking ties at one position.
func TestClassOpsTableMatchesUpstream(t *testing.T) {
	want := []classOp{
		{"<|--", headTriangle, headNone, lineSolid},
		{"--|>", headNone, headTriangle, lineSolid},
		{"<|..", headTriangle, headNone, lineDotted},
		{"..|>", headNone, headTriangle, lineDotted},
		{"*--", headDiamondFill, headNone, lineSolid},
		{"--*", headNone, headDiamondFill, lineSolid},
		{"o--", headDiamondOpen, headNone, lineSolid},
		{"--o", headNone, headDiamondOpen, lineSolid},
		{"<--", headArrow, headNone, lineSolid},
		{"-->", headNone, headArrow, lineSolid},
		{"<..", headArrow, headNone, lineDotted},
		{"..>", headNone, headArrow, lineDotted},
		{"--", headNone, headNone, lineSolid},
		{"..", headNone, headNone, lineDotted},
	}
	if !reflect.DeepEqual(classOps, want) {
		t.Errorf("classOps = %v, want %v", classOps, want)
	}
}

// Ports class_renders_compartments (mermaid.rs:4401).
func TestClassRendersCompartments(t *testing.T) {
	out := plain(t, "classDiagram\n class Animal {\n +int age\n +isMammal() bool\n }\n Animal <|-- Duck")
	for _, want := range []string{"Animal", "+int age", "+isMammal() bool"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "├") || !strings.Contains(out, "┤") {
		t.Errorf("section rules:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	name := lineIndex(t, lines, "Animal")
	attr := lineIndex(t, lines, "+int age")
	method := lineIndex(t, lines, "+isMammal() bool")
	if !(name < attr && attr < method) {
		t.Errorf("compartment order name < attrs < methods:\n%s", out)
	}
}

// Ports class_inheritance_triangle_at_parent (mermaid.rs:4423).
func TestClassInheritanceTriangleAtParent(t *testing.T) {
	out := plain(t, "classDiagram\n Animal <|-- Duck\n Animal <|-- Fish")
	if !strings.Contains(out, "△") {
		t.Fatalf("hollow triangle:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	animal := lineIndex(t, lines, "Animal")
	duck := lineIndex(t, lines, "Duck")
	if animal >= duck {
		t.Errorf("parent above child:\n%s", out)
	}
	tri := lineIndex(t, lines, "△")
	if !(tri >= animal && tri < duck) {
		t.Errorf("triangle at parent end:\n%s", out)
	}
}

// Ports class_realization_is_dotted_triangle (mermaid.rs:4438).
func TestClassRealizationIsDottedTriangle(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n IShape <|.. Circle")
	if g.edges[0].headFrom != headTriangle {
		t.Errorf("headFrom = %v, want Triangle", g.edges[0].headFrom)
	}
	if g.edges[0].line != lineDotted {
		t.Errorf("line = %v, want Dotted", g.edges[0].line)
	}
	out := plain(t, "classDiagram\n IShape <|.. Circle")
	if !strings.Contains(out, "╎") && !strings.Contains(out, "╌") {
		t.Errorf("%s", out)
	}
}

// Ports class_composition_and_aggregation_diamonds (mermaid.rs:4447).
func TestClassCompositionAndAggregationDiamonds(t *testing.T) {
	out := plain(t, "classDiagram\n Car *-- Engine\n Pond o-- Duck")
	if !strings.Contains(out, "◆") {
		t.Errorf("filled diamond:\n%s", out)
	}
	if !strings.Contains(out, "◇") {
		t.Errorf("open diamond:\n%s", out)
	}
}

// Ports class_dependency_dotted_arrow (mermaid.rs:4454).
func TestClassDependencyDottedArrow(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n A ..> B")
	if g.edges[0].headTo != headArrow {
		t.Errorf("headTo = %v, want Arrow", g.edges[0].headTo)
	}
	if g.edges[0].line != lineDotted {
		t.Errorf("line = %v, want Dotted", g.edges[0].line)
	}
}

// Ports class_colon_members_merge_with_block (mermaid.rs:4461).
func TestClassColonMembersMergeWithBlock(t *testing.T) {
	out := plain(t, "classDiagram\n class Duck {\n +swim()\n }\n Duck : +String beakColor\n S --> Duck")
	if !strings.Contains(out, "+swim()") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "+String beakColor") {
		t.Errorf("%s", out)
	}
}

// Ports class_annotation_renders_guillemets (mermaid.rs:4470).
func TestClassAnnotationRendersGuillemets(t *testing.T) {
	out := plain(t, "classDiagram\n <<interface>> Shape\n Shape <|.. Circle")
	if !strings.Contains(out, "«interface»") {
		t.Errorf("%s", out)
	}
}

// Ports class_generics_display_as_angle_brackets (mermaid.rs:4476).
func TestClassGenericsDisplayAsAngleBrackets(t *testing.T) {
	out := plain(t, "classDiagram\n Shape~T~ : +area() T\n S --> Shape~T~")
	if !strings.Contains(out, "Shape<T>") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "~") {
		t.Errorf("%s", out)
	}
}

// Ports class_cardinalities_fold_into_label (mermaid.rs:4483).
func TestClassCardinalitiesFoldIntoLabel(t *testing.T) {
	out := plain(t, "classDiagram\n Student \"many\" --> \"1\" School : attends")
	if !strings.Contains(out, "many attends 1") {
		t.Errorf("%s", out)
	}
}

// Ports class_from_end_head_survives_fan_out_jog (mermaid.rs:4489).
func TestClassFromEndHeadSurvivesFanOutJog(t *testing.T) {
	out := plain(t, "classDiagram\n Animal <|-- Duck\n Animal <|-- Fish\n Animal <|-- Cow")
	if got := strings.Count(out, "△") + strings.Count(out, "▽"); got != 1 {
		t.Errorf("merged from-end glyph on the parent border: got %d:\n%s", got, out)
	}
}

// Ports class_empty_class_is_plain_titled_box (mermaid.rs:4499).
func TestClassEmptyClassIsPlainTitledBox(t *testing.T) {
	out := plain(t, "classDiagram\n class Loner\n A --> Loner")
	if !strings.Contains(out, "Loner") {
		t.Errorf("%s", out)
	}
}

// Ports class_unknown_statement_falls_back (mermaid.rs:4505).
func TestClassUnknownStatementFallsBack(t *testing.T) {
	out := plain(t, "classDiagram\n A --> B\n total garbage here")
	if !strings.Contains(out, "mermaid: classDiagram") {
		t.Errorf("%s", out)
	}
}

// Ports class_member_cap_ellipsis (mermaid.rs:4511).
func TestClassMemberCapEllipsis(t *testing.T) {
	var src strings.Builder
	src.WriteString("classDiagram\n class Big {\n")
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&src, " +field%d\n", i)
	}
	src.WriteString(" }\n A --> Big")
	out := plain(t, src.String())
	if !strings.Contains(out, "+field7") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "+field9") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "…") {
		t.Errorf("%s", out)
	}
}

// Ports class_direction_lr (mermaid.rs:4524).
func TestClassDirectionLR(t *testing.T) {
	out := plain(t, "classDiagram\n direction LR\n A --> B")
	lines := strings.Split(out, "\n")
	line := lines[lineIndex(t, lines, "A")]
	if !strings.Contains(line, "B") {
		t.Errorf("%s", out)
	}
}

// Go-specific: successful renders report the classDiagram family.
func TestClassDiagramTypeReported(t *testing.T) {
	art := renderAt(t, "classDiagram\n A --> B", 120)
	if art.Fallback || art.DiagramType != "classDiagram" {
		t.Errorf("DiagramType = %q, Fallback = %v", art.DiagramType, art.Fallback)
	}
}

// Go-specific: the leftmost operator position wins even when a later table
// entry sits further left than an earlier one (mermaid.rs:1106 scans
// positions in the outer loop).
func TestClassLeftmostOpWins(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n A --> B : x <|-- y")
	if len(g.edges) != 1 {
		t.Fatalf("edges = %d, want 1", len(g.edges))
	}
	e := g.edges[0]
	if e.headTo != headArrow || e.headFrom != headNone {
		t.Errorf("leftmost --> must win over the later <|--: %+v", e)
	}
	if e.label != "x <|-- y" {
		t.Errorf("label = %q, want %q", e.label, "x <|-- y")
	}
}

// Go-specific: at one scan position, table order breaks the tie, so --|>
// matches before its prefix -- (mermaid.rs:1107).
func TestClassTableOrderBreaksTies(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n A --|> B")
	if g.edges[0].headTo != headTriangle || g.edges[0].line != lineSolid {
		t.Errorf("--|> must beat its prefix --: %+v", g.edges[0])
	}
}

// Go-specific: ops starting or ending in 'o' are rejected inside identifiers,
// falling through to the bare -- entry (mermaid.rs:1109-1118).
func TestClassIDCharGuardsAroundO(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n foo--bar")
	if _, ok := g.index["foo"]; !ok {
		t.Fatal("o-- inside an id must not match; lhs is foo")
	}
	if g.edges[0].headFrom != headNone || g.edges[0].headTo != headNone {
		t.Errorf("bare -- expected: %+v", g.edges[0])
	}
	g2, _ := parseClassOK(t, "classDiagram\n A --order")
	if _, ok := g2.index["order"]; !ok {
		t.Fatal("--o before an id char must not match; rhs is order")
	}
	if g2.edges[0].headTo != headNone {
		t.Errorf("bare -- expected: %+v", g2.edges[0])
	}
}

// Go-specific: member cap boundaries — the 8th member lands, the 9th becomes
// the ellipsis entry, the 10th is dropped (mermaid.rs:1094-1098).
func TestClassMemberCapBoundary(t *testing.T) {
	var info classInfo
	for i := 0; i < 8; i++ {
		pushMember(&info, fmt.Sprintf("attr%d", i))
	}
	if len(info.attrs) != 8 || info.attrs[7] != "attr7" {
		t.Fatalf("8 members must land verbatim: %v", info.attrs)
	}
	pushMember(&info, "attr8")
	if len(info.attrs) != 9 || info.attrs[8] != "…" {
		t.Fatalf("9th member must become the ellipsis: %v", info.attrs)
	}
	pushMember(&info, "attr9")
	if len(info.attrs) != 9 {
		t.Fatalf("10th member must be dropped: %v", info.attrs)
	}
}

// Go-specific: display_generics toggles < and > per ~ across the whole
// string; an odd count leaves an unbalanced < (mermaid.rs:1186).
func TestDisplayGenericsToggle(t *testing.T) {
	cases := []struct{ in, want string }{
		{"List~T~", "List<T>"},
		{"Map~K,V~", "Map<K,V>"},
		{"a~b~c~d~e", "a<b>c<d>e"},
		{"odd~", "odd<"},
		{"~~", "<>"},
		{"none", "none"},
	}
	for _, c := range cases {
		if got := displayGenerics(c.in); got != c.want {
			t.Errorf("displayGenerics(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Go-specific: generics convert BEFORE entity decoding, so a decoded &#126;
// tilde stays literal instead of toggling (mermaid.rs:1088).
func TestClassMemberGenericsBeforeEntities(t *testing.T) {
	var info classInfo
	pushMember(&info, "x ~T~ \"&#126;\"")
	if len(info.attrs) != 1 || info.attrs[0] != "x <T> \"~\"" {
		t.Fatalf("generics must run before entity decoding: %v", info.attrs)
	}
}

// Ports the push_member part of direct_push_sinks_decode_entities
// (mermaid.rs:3820): member text decodes named entities into attrs.
func TestClassMemberDecodesEntities(t *testing.T) {
	var info classInfo
	pushMember(&info, "+run &lt;R&gt;")
	if len(info.attrs) != 1 || info.attrs[0] != "+run <R>" {
		t.Fatalf("attrs = %v, want [+run <R>]", info.attrs)
	}
}

// Go-specific: an annotation statement missing >> aborts the parse
// (mermaid.rs:1026 propagates the split failure).
func TestClassAnnotationMissingCloseAborts(t *testing.T) {
	if _, _, ok := parseClass("classDiagram\n <<interface Shape"); ok {
		t.Fatal("annotation without >> must fail the diagram")
	}
}

// Go-specific: cardinalities are raw quoted text — never entity-decoded or
// cleaned (mermaid.rs:1128-1129).
func TestClassCardinalitiesStayRaw(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n A \"1&lt;\" --> B")
	if g.edges[0].label != "1&lt;" {
		t.Errorf("label = %q, want raw %q", g.edges[0].label, "1&lt;")
	}
}

// Ports the parse_class part of direct_push_sinks_decode_entities
// (mermaid.rs:3798): the relation label decodes HTML entities; quotes protect
// the entity's ';' from statement splitting and stay in the label.
func TestClassRelationLabelDecodesEntities(t *testing.T) {
	g, _ := parseClassOK(t, "classDiagram\n  A --> B : \"uses &lt;X&gt;\"")
	found := false
	for _, e := range g.edges {
		if strings.Contains(e.label, "uses <X>") && !strings.Contains(e.label, "&lt;") {
			found = true
		}
	}
	if !found {
		t.Errorf("relation label must decode entities: %+v", g.edges)
	}
}
