// ABOUTME: Class-diagram parser: relation operator table, class bodies and
// ABOUTME: members, annotations, cardinalities, and generics display.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// classOp is one relation operator: the token, the head drawn at each end,
// and the line kind.
type classOp struct {
	op       string
	headFrom head
	headTo   head
	line     lineKind
}

// classOps is scanned leftmost-position-first with table order breaking ties
// at one position, so longer operators shadow their prefixes (mermaid.rs:927).
// Dotted composition/aggregation (*.., o..) do not exist upstream.
var classOps = []classOp{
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

// classInfo carries a node's compartment content, shared by the class and ER
// parsers (mermaid.rs:944). hasAnnotation distinguishes an absent annotation
// from an empty one (upstream Option<String>).
type classInfo struct {
	annotation    string
	hasAnnotation bool
	attrs         []string
	methods       []string
}

// renderClassDiagram parses and renders a classDiagram source through the
// shared compartment renderer (mermaid.rs:80). It declines (matched=false)
// whenever parseClass fails, so the source falls through to the framed
// fallback (mermaid.rs:70-92), and maps layout errors to fallback reasons.
func renderClassDiagram(src string, maxWidth int) (Art, FallbackReason, bool) {
	g, infos, ok := parseClass(src)
	if !ok {
		return Art{}, FallbackNone, false
	}
	art, ov := renderClass(g, infos, maxWidth)
	switch ov {
	case oversizeWidth:
		return Art{}, FallbackTooWide, true
	case oversizeCells:
		return Art{}, FallbackOversize, true
	}
	art.DiagramType = "classDiagram"
	return art, FallbackNone, true
}

// parseClass parses a classDiagram source (mermaid.rs:951). The header's
// first token lowercased must start with "classdiagram". Class bodies collect
// members without validation; outside a body, statements dispatch to
// direction, skips, class declarations, annotations, relations, then
// colon-form members — anything else fails the whole diagram.
func parseClass(src string) (*graph, []classInfo, bool) {
	var statements []string
	for _, line := range sourceLines(src) {
		statements = splitStatements(line, statements)
	}
	if len(statements) == 0 {
		return nil, nil, false
	}
	if !strings.HasPrefix(asciiLower(firstField(statements[0])), "classdiagram") {
		return nil, nil, false
	}

	g := newGraph(dirDown)
	var infos []classInfo
	curClass := -1

	for _, st := range statements[1:] {
		if curClass >= 0 {
			if st == "}" {
				curClass = -1
			} else {
				pushMember(&infos[curClass], st)
			}
			continue
		}
		switch asciiLower(firstField(st)) {
		case "direction":
			g.dir = dirFromToken(secondField(st))
			continue
		case "note", "callback", "click", "link", "style", "cssclass", "classdef", "namespace", "}":
			continue
		case "class":
			rest := strings.TrimSpace(st[len("class"):])
			name, open := rest, false
			if n, cut := strings.CutSuffix(rest, "{"); cut {
				name, open = strings.TrimSpace(n), true
			}
			if name == "" || containsWhitespace(name) {
				return nil, nil, false
			}
			idx, ok := g.nodeIndex(name, nil, shapeRect)
			if !ok {
				return nil, nil, false
			}
			infos = syncInfos(g, infos)
			if open {
				curClass = idx
			}
			continue
		}
		if ann, isAnn := strings.CutPrefix(st, "<<"); isAnn {
			annBody, rest, found := strings.Cut(ann, ">>")
			if !found {
				return nil, nil, false
			}
			name := strings.TrimSpace(rest)
			if name == "" || containsWhitespace(name) {
				return nil, nil, false
			}
			idx, ok := g.nodeIndex(name, nil, shapeRect)
			if !ok {
				return nil, nil, false
			}
			infos = syncInfos(g, infos)
			infos[idx].annotation = strings.TrimSpace(annBody)
			infos[idx].hasAnnotation = true
			continue
		}
		if rel, isRel := parseClassRelation(st); isRel {
			f, ok := g.nodeIndex(rel.from, nil, shapeRect)
			if !ok {
				return nil, nil, false
			}
			infos = syncInfos(g, infos)
			t, ok := g.nodeIndex(rel.to, nil, shapeRect)
			if !ok {
				return nil, nil, false
			}
			infos = syncInfos(g, infos)
			if len(g.edges) >= maxEdges {
				return nil, nil, false
			}
			g.edges = append(g.edges, edge{
				from:     f,
				to:       t,
				label:    rel.label,
				headTo:   rel.headTo,
				headFrom: rel.headFrom,
				line:     rel.line,
			})
			continue
		}
		if id, member, found := strings.Cut(st, ":"); found {
			id = strings.TrimSpace(id)
			member = strings.TrimSpace(member)
			if id == "" || containsWhitespace(id) || member == "" {
				return nil, nil, false
			}
			idx, ok := g.nodeIndex(id, nil, shapeRect)
			if !ok {
				return nil, nil, false
			}
			infos = syncInfos(g, infos)
			pushMember(&infos[idx], member)
			continue
		}
		return nil, nil, false
	}

	if len(g.nodes) == 0 {
		return nil, nil, false
	}
	infos = syncInfos(g, infos)
	return g, infos, true
}

// syncInfos pads infos with zero values until it parallels the node list
// (mermaid.rs:1075).
func syncInfos(g *graph, infos []classInfo) []classInfo {
	for len(infos) < len(g.nodes) {
		infos = append(infos, classInfo{})
	}
	return infos
}

// pushMember records one class member (mermaid.rs:1081): a <<annotation>>
// sets the annotation (silently dropped when >> is missing); otherwise the
// member is generics-converted THEN entity-decoded, classified as a method
// when it contains a parenthesis, and capped at maxMembers with a single
// ellipsis entry marking the cut.
func pushMember(info *classInfo, raw string) {
	if ann, isAnn := strings.CutPrefix(raw, "<<"); isAnn {
		if annBody, _, found := strings.Cut(ann, ">>"); found {
			info.annotation = strings.TrimSpace(annBody)
			info.hasAnnotation = true
		}
		return
	}
	member := decodeHTMLEntities(displayGenerics(strings.TrimSpace(raw)))
	list := &info.attrs
	if strings.Contains(member, "(") {
		list = &info.methods
	}
	if len(*list) < maxMembers {
		*list = append(*list, member)
	} else if len(*list) == maxMembers {
		*list = append(*list, "…")
	}
}

// classRelation is one parsed relation statement: endpoint ids, end heads,
// line kind, and the composed "card_from label card_to" edge label.
type classRelation struct {
	from     string
	to       string
	headFrom head
	headTo   head
	line     lineKind
	label    string
}

// parseClassRelation scans rune positions left to right, trying the classOps
// in table order at each position; the first match wins (mermaid.rs:1101).
// Ops starting or ending in 'o' are rejected against adjacent id chars so
// composition markers never match inside identifiers. Cardinalities are
// stripped as raw quoted text; the relation label is entity-decoded; the two
// never mix conventions. Upstream's char_byte position lookups are replaced
// by tracking the byte offset alongside the rune position.
func parseClassRelation(st string) (classRelation, bool) {
	chars := []rune(st)
	found := false
	var foundByte int
	var op classOp
	bytePos := 0
scan:
	for pos := 0; pos < len(chars); pos++ {
		rest := st[bytePos:]
		for _, cand := range classOps {
			if !strings.HasPrefix(rest, cand.op) {
				continue
			}
			if cand.op[0] == 'o' && pos > 0 && isIDChar(chars[pos-1]) {
				continue
			}
			if cand.op[len(cand.op)-1] == 'o' {
				after := pos + len(cand.op)
				if after < len(chars) && isIDChar(chars[after]) {
					continue
				}
			}
			found, foundByte, op = true, bytePos, cand
			break scan
		}
		bytePos += utf8.RuneLen(chars[pos])
	}
	if !found {
		return classRelation{}, false
	}
	lhs := strings.TrimSpace(st[:foundByte])
	rhs := strings.TrimSpace(st[foundByte+len(op.op):])

	lhs, cardFrom := stripCardinalitySuffix(lhs)
	rhs, cardTo := stripCardinalityPrefix(rhs)
	toID := strings.TrimSpace(rhs)
	relLabel := ""
	if t, l, hasLabel := strings.Cut(rhs, ":"); hasLabel {
		toID = strings.TrimSpace(t)
		relLabel = decodeHTMLEntities(strings.TrimSpace(l))
	}
	if lhs == "" || toID == "" || containsWhitespace(lhs) || containsWhitespace(toID) {
		return classRelation{}, false
	}
	return classRelation{
		from:     lhs,
		to:       toID,
		headFrom: op.headFrom,
		headTo:   op.headTo,
		line:     op.line,
		label:    joinLabelParts(cardFrom, relLabel, cardTo),
	}, true
}

// joinLabelParts joins the non-empty parts with single spaces
// (mermaid.rs:1141); all-empty parts yield the unlabeled edge convention "".
func joinLabelParts(parts ...string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}

// stripCardinalitySuffix splits a trailing quoted cardinality off lhs text:
// `A "1"` yields ("A", "1"); the quoted text stays raw (mermaid.rs:1166).
func stripCardinalitySuffix(s string) (string, string) {
	t := strings.TrimRightFunc(s, unicode.IsSpace)
	if rest, cut := strings.CutSuffix(t, `"`); cut {
		if q := strings.LastIndex(rest, `"`); q >= 0 {
			return strings.TrimRightFunc(rest[:q], unicode.IsSpace), rest[q+1:]
		}
	}
	return t, ""
}

// stripCardinalityPrefix is the mirror image for rhs text: `"1" B` yields
// ("B", "1") (mermaid.rs:1176).
func stripCardinalityPrefix(s string) (string, string) {
	t := strings.TrimLeftFunc(s, unicode.IsSpace)
	if rest, cut := strings.CutPrefix(t, `"`); cut {
		if q := strings.Index(rest, `"`); q >= 0 {
			return strings.TrimLeftFunc(rest[q+1:], unicode.IsSpace), rest[:q]
		}
	}
	return t, ""
}

// displayGenerics replaces each ~ with alternating < and >, a stateful
// toggle across the whole string starting with < (mermaid.rs:1186). An odd
// count leaves an unbalanced <.
func displayGenerics(s string) string {
	if !strings.Contains(s, "~") {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	open := false
	for _, c := range s {
		if c == '~' {
			if open {
				out.WriteByte('>')
			} else {
				out.WriteByte('<')
			}
			open = !open
		} else {
			out.WriteRune(c)
		}
	}
	return out.String()
}
