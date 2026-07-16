// ABOUTME: State-diagram parser: transitions with chains and labels, state
// ABOUTME: declarations with aliases and stereotypes, [*] markers, and notes.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"unicode"
)

// renderState parses and renders a stateDiagram source through the flowchart
// layout (mermaid.rs:78). It declines (matched=false) whenever parseState
// fails, so the source falls through to the framed fallback (mermaid.rs:70-92),
// and maps layout errors to fallback reasons.
func renderState(src string, maxWidth int) (Art, FallbackReason, bool) {
	g, ok := parseState(src)
	if !ok {
		return Art{}, FallbackNone, false
	}
	art, ov := layoutFlowchart(g, maxWidth)
	switch ov {
	case oversizeWidth:
		return Art{}, FallbackTooWide, true
	case oversizeCells:
		return Art{}, FallbackOversize, true
	}
	art.DiagramType = "stateDiagram"
	return art, FallbackNone, true
}

// dirFromToken maps a direction token to a flow direction; anything but
// LR/RL/BT, including a missing token, flows down (mermaid.rs:200).
func dirFromToken(tok string) dir {
	switch asciiUpper(tok) {
	case "LR":
		return dirRight
	case "RL":
		return dirLeft
	case "BT":
		return dirUp
	}
	return dirDown
}

// secondField returns the second whitespace-separated token of s, or "".
func secondField(s string) string {
	fields := strings.Fields(s)
	if len(fields) > 1 {
		return fields[1]
	}
	return ""
}

// containsWhitespace reports whether s has any Unicode whitespace, matching
// Rust contains(char::is_whitespace).
func containsWhitespace(s string) bool {
	return strings.ContainsFunc(s, unicode.IsSpace)
}

// parseState parses a stateDiagram source (mermaid.rs:737). The header's
// first token lowercased must start with "statediagram", accepting both
// stateDiagram and stateDiagram-v2. Notes are skipped, composite-state bodies
// parse flat (the closing brace and concurrency separator are ignored), and
// any free-text statement fails the whole diagram.
func parseState(src string) (*graph, bool) {
	var statements []string
	for _, line := range sourceLines(src) {
		statements = splitStatements(line, statements)
	}
	if len(statements) == 0 {
		return nil, false
	}
	if !strings.HasPrefix(asciiLower(firstField(statements[0])), "statediagram") {
		return nil, false
	}

	g := newGraph(dirDown)
	inNote := false
	for _, st := range statements[1:] {
		if inNote {
			if asciiLower(st) == "end note" {
				inNote = false
			}
			continue
		}
		switch asciiLower(firstField(st)) {
		case "direction":
			g.dir = dirFromToken(secondField(st))
		case "note":
			if !strings.Contains(st, ":") {
				inNote = true
			}
		case "state":
			if !parseStateDecl(st, g) {
				return nil, false
			}
		case "classdef", "class", "hide", "scale", "}", "--":
		default:
			if strings.Contains(st, "-->") {
				if !parseTransition(st, g) {
					return nil, false
				}
			} else if !parseStateDesc(st, g) {
				return nil, false
			}
		}
		if g.overCap {
			return nil, false
		}
	}

	if len(g.nodes) == 0 {
		return nil, false
	}
	return g, true
}

// parseStateDecl handles a `state ...` declaration (mermaid.rs:813): quoted
// descriptions with a literal `as` alias prefix (no whitespace required after
// it; a missing alias falls back to the label text as the id), stereotype
// forms where only <<choice>> becomes a diamond, and composite openers whose
// trailing braces are dropped.
func parseStateDecl(st string, g *graph) bool {
	rest := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(st[len("state"):]), "{"))
	if rest == "" {
		return true
	}
	if q, quoted := strings.CutPrefix(rest, `"`); quoted {
		label, after, found := strings.Cut(q, `"`)
		if !found {
			return false
		}
		id := label
		if tail, hasAs := strings.CutPrefix(strings.TrimSpace(after), "as"); hasAs {
			id = strings.TrimSpace(tail)
		}
		_, ok := g.nodeLabel(id, decodeHTMLEntities(label))
		return ok
	}
	sh := shapeRound
	id := rest
	stereotyped := false
	if pos := strings.Index(rest, "<<"); pos >= 0 {
		stereo := strings.TrimSpace(strings.TrimRight(rest[pos+2:], ">"))
		if stereo == "choice" {
			sh = shapeDiamond
		}
		id = strings.TrimSpace(rest[:pos])
		stereotyped = true
	}
	if id == "" || containsWhitespace(id) {
		return false
	}
	var label *string
	if stereotyped {
		label = &id
	}
	_, ok := g.nodeIndex(id, label, sh)
	return ok
}

// parseTransition parses `A --> B --> C` chains with optional per-segment
// `: label` text (mermaid.rs:847). Labels are entity-decoded but NOT
// clean_label'd; extra dashes from longer arrows are trimmed off both sides,
// which also eats legitimate trailing dashes in ids. A dangling arrow or a
// non-empty id between two arrows fails the diagram.
func parseTransition(st string, g *graph) bool {
	rest := st
	prev := -1
	for {
		lhs, rhs, found := strings.Cut(rest, "-->")
		if !found {
			return true
		}
		fromID := strings.TrimSpace(strings.TrimRight(strings.TrimRightFunc(lhs, unicode.IsSpace), "-"))
		var from int
		if prev >= 0 {
			if fromID != "" {
				return false
			}
			from = prev
		} else {
			if fromID == "" {
				return false
			}
			f, ok := stateEndpoint(g, fromID, true)
			if !ok {
				return false
			}
			from = f
		}
		toPart, tail := rhs, ""
		if t, _, chained := strings.Cut(rhs, "-->"); chained {
			toPart = t
			tail = rhs[len(t):]
		}
		label := ""
		if t, l, hasLabel := strings.Cut(toPart, ":"); hasLabel {
			toPart = t
			label = decodeHTMLEntities(strings.TrimSpace(l))
		}
		s := strings.TrimLeftFunc(toPart, unicode.IsSpace)
		s = strings.TrimLeft(s, ">")
		s = strings.TrimRightFunc(s, unicode.IsSpace)
		s = strings.TrimRight(s, "-")
		toID := strings.TrimSpace(s)
		if toID == "" {
			return false
		}
		to, ok := stateEndpoint(g, toID, false)
		if !ok {
			return false
		}
		if len(g.edges) >= maxEdges {
			g.overCap = true
			return true
		}
		g.edges = append(g.edges, edge{
			from:     from,
			to:       to,
			label:    label,
			headTo:   headArrow,
			headFrom: headNone,
			line:     lineSolid,
		})
		prev = to
		rest = tail
	}
}

// stateEndpoint resolves a transition endpoint id: the [*] marker maps to a
// synthetic "[*]start"/"[*]end" node labeled ● (mermaid.rs:902); every other
// id registers as a Round state.
func stateEndpoint(g *graph, id string, isSource bool) (int, bool) {
	if id == "[*]" {
		key := "[*]end"
		if isSource {
			key = "[*]start"
		}
		label := "●"
		return g.nodeIndex(key, &label, shapeRound)
	}
	return g.nodeIndex(id, nil, shapeRound)
}

// parseStateDesc handles `id : description` labels (entity-decoded, not
// clean_label'd) and bare state ids; any other free text fails the diagram
// (mermaid.rs:910).
func parseStateDesc(st string, g *graph) bool {
	if id, desc, found := strings.Cut(st, ":"); found {
		id = strings.TrimSpace(id)
		desc = strings.TrimSpace(desc)
		if id == "" || containsWhitespace(id) || desc == "" {
			return false
		}
		_, ok := g.nodeLabel(id, decodeHTMLEntities(desc))
		return ok
	}
	if !containsWhitespace(st) {
		_, ok := g.nodeIndex(st, nil, shapeRound)
		return ok
	}
	return false
}
