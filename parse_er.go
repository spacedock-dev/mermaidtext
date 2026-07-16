// ABOUTME: ER-diagram parser: entity declarations with bracket aliases,
// ABOUTME: attribute blocks, and six-char cardinality relationship operators.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import "strings"

// renderERDiagram parses and renders an erDiagram source through the shared
// compartment renderer (mermaid.rs:83). It declines (matched=false) whenever
// parseER fails, so the source falls through to the framed fallback
// (mermaid.rs:70-92), and maps layout errors to fallback reasons.
func renderERDiagram(src string, maxWidth int) (Art, FallbackReason, bool) {
	g, infos, ok := parseER(src)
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
	art.DiagramType = "erDiagram"
	return art, FallbackNone, true
}

// parseER parses an erDiagram source (mermaid.rs:1200). The header's first
// token must equal "erdiagram" ASCII-case-insensitively — exact match, unlike
// the prefix-matched state and class headers. Entity bodies collect
// attributes without validation; a relationship statement must be exactly
// three whitespace tokens around a six-char operator; anything else must be a
// single-token entity declaration or the whole diagram fails.
func parseER(src string) (*graph, []classInfo, bool) {
	var statements []string
	for _, line := range sourceLines(src) {
		statements = splitStatements(line, statements)
	}
	if len(statements) == 0 {
		return nil, nil, false
	}
	if asciiLower(firstField(statements[0])) != "erdiagram" {
		return nil, nil, false
	}

	g := newGraph(dirDown)
	var infos []classInfo
	curEntity := -1

	for _, st := range statements[1:] {
		if curEntity >= 0 {
			if st == "}" {
				curEntity = -1
			} else {
				pushERAttribute(&infos[curEntity], st)
			}
			continue
		}
		if rel, labelPart, hasLabel, isRel := splitERRelationship(st); isRel {
			tokens := strings.Fields(rel)
			if len(tokens) != 3 {
				return nil, nil, false
			}
			cardL, cardR, line, ok := parseEROp(tokens[1])
			if !ok {
				return nil, nil, false
			}
			f, ok := erEntity(g, &infos, tokens[0])
			if !ok {
				return nil, nil, false
			}
			t, ok := erEntity(g, &infos, tokens[2])
			if !ok {
				return nil, nil, false
			}
			if len(g.edges) >= maxEdges {
				return nil, nil, false
			}
			relLabel := ""
			if hasLabel {
				relLabel = cleanLabel(labelPart)
			}
			g.edges = append(g.edges, edge{
				from:     f,
				to:       t,
				label:    joinLabelParts(cardL, relLabel, cardR),
				headTo:   headNone,
				headFrom: headNone,
				line:     line,
			})
			continue
		}
		decl, open := st, false
		if d, cut := strings.CutSuffix(st, "{"); cut {
			decl, open = strings.TrimSpace(d), true
		}
		if decl == "" || len(strings.Fields(decl)) != 1 {
			return nil, nil, false
		}
		idx, ok := erEntity(g, &infos, decl)
		if !ok {
			return nil, nil, false
		}
		if open {
			curEntity = idx
		}
	}

	if len(g.nodes) == 0 {
		return nil, nil, false
	}
	infos = syncInfos(g, infos)
	return g, infos, true
}

// erEntity registers one entity token (mermaid.rs:1286). A bracket alias
// `p[Person]` registers through nodeLabel — a new aliased entity therefore
// gets Round — while a plain token registers Rect. infos is padded after a
// successful registration only.
func erEntity(g *graph, infos *[]classInfo, token string) (int, bool) {
	var idx int
	var ok bool
	if open := strings.Index(token, "["); open >= 0 {
		id := token[:open]
		label := cleanLabel(strings.TrimRight(token[open+1:], "]"))
		if id == "" || label == "" {
			return 0, false
		}
		idx, ok = g.nodeLabel(id, label)
	} else {
		idx, ok = g.nodeIndex(token, nil, shapeRect)
	}
	if !ok {
		return 0, false
	}
	*infos = syncInfos(g, *infos)
	return idx, true
}

// splitERRelationship splits a statement at the first colon and reports
// whether any whitespace token of the part before it parses as an ER operator
// (mermaid.rs:1301).
func splitERRelationship(st string) (rel, label string, hasLabel, isRel bool) {
	rel = st
	if r, l, found := strings.Cut(st, ":"); found {
		rel, label, hasLabel = r, strings.TrimSpace(l), true
	}
	for _, tok := range strings.Fields(rel) {
		if _, _, _, ok := parseEROp(tok); ok {
			return rel, label, hasLabel, true
		}
	}
	return "", "", false, false
}

// parseEROp decodes a relationship operator: exactly six ASCII bytes, a
// -- or .. middle, and a cardinality half on each side (mermaid.rs:1310).
func parseEROp(tok string) (cardL, cardR string, line lineKind, ok bool) {
	if len(tok) != 6 {
		return "", "", lineSolid, false
	}
	for i := 0; i < len(tok); i++ {
		if tok[i] >= 0x80 {
			return "", "", lineSolid, false
		}
	}
	switch tok[2:4] {
	case "--":
		line = lineSolid
	case "..":
		line = lineDotted
	default:
		return "", "", lineSolid, false
	}
	cardL, ok = erCard(tok[:2])
	if !ok {
		return "", "", lineSolid, false
	}
	cardR, ok = erCard(tok[4:6])
	if !ok {
		return "", "", lineSolid, false
	}
	return cardL, cardR, line, true
}

// erCard maps one cardinality half to its display string; both orientations
// map identically (mermaid.rs:1322).
func erCard(tok string) (string, bool) {
	switch tok {
	case "|o", "o|":
		return "0..1", true
	case "||":
		return "1", true
	case "}o", "o{":
		return "0..*", true
	case "}|", "|{":
		return "1..*", true
	}
	return "", false
}

// pushERAttribute records one attribute line (mermaid.rs:1332): whitespace
// tokens up to (excluding) the first quote-led token — trailing quoted
// comments drop — joined single-spaced and entity-decoded, always appended to
// attrs under the same cap-plus-ellipsis rule as class members.
func pushERAttribute(info *classInfo, raw string) {
	var parts []string
	for _, tok := range strings.Fields(raw) {
		if strings.HasPrefix(tok, `"`) {
			break
		}
		parts = append(parts, tok)
	}
	if len(parts) == 0 {
		return
	}
	line := decodeHTMLEntities(strings.Join(parts, " "))
	if len(info.attrs) < maxMembers {
		info.attrs = append(info.attrs, line)
	} else if len(info.attrs) == maxMembers {
		info.attrs = append(info.attrs, "…")
	}
}
