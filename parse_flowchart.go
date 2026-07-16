// ABOUTME: Flowchart/graph parser: header and direction, subgraph declarations,
// ABOUTME: node shapes and labels, edge operators with heads, chains, fan-out.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import "strings"

// asciiLower lowercases ASCII letters only, matching Rust to_ascii_lowercase.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// asciiUpper uppercases ASCII letters only, matching Rust to_ascii_uppercase.
func asciiUpper(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}, s)
}

// firstField returns the first whitespace-separated token of s, or "".
func firstField(s string) string {
	for _, f := range strings.Fields(s) {
		return f
	}
	return ""
}

// renderFlowchart parses and renders a graph/flowchart diagram. It declines
// (matched=false) whenever parseGraph fails — upstream parse_graph returns
// None and render falls through to the next parser and ultimately the framed
// fallback (mermaid.rs:70-92) — and maps layout errors to fallback reasons:
// Oversize::Width to FallbackTooWide, Oversize::Cells to FallbackOversize.
func renderFlowchart(src string, maxWidth int) (Art, FallbackReason, bool) {
	g := parseGraph(src)
	if g == nil {
		return Art{}, FallbackNone, false
	}
	var art Art
	var ov oversize
	if len(g.groups) == 0 {
		art, ov = layoutFlowchart(g, maxWidth)
	} else {
		art, ov = renderGrouped(g, maxWidth)
	}
	switch ov {
	case oversizeWidth:
		return Art{}, FallbackTooWide, true
	case oversizeCells:
		return Art{}, FallbackOversize, true
	}
	art.DiagramType = "flowchart"
	return art, FallbackNone, true
}

// parseGraph parses a graph/flowchart source into a graph, or nil when the
// header is not graph/flowchart or any statement invalidates the diagram
// (mermaid.rs:188). Upstream render then falls through to the next parser
// and ultimately the framed fallback.
func parseGraph(src string) *graph {
	var statements []string
	for _, line := range sourceLines(src) {
		statements = splitStatements(line, statements)
	}
	if len(statements) == 0 {
		return nil
	}
	headerTokens := strings.Fields(statements[0])
	kind := asciiLower(headerTokens[0])
	if kind != "graph" && kind != "flowchart" {
		return nil
	}
	dirToken := "TB"
	if len(headerTokens) > 1 {
		dirToken = headerTokens[1]
	}
	var d dir
	switch asciiUpper(dirToken) {
	case "LR":
		d = dirRight
	case "RL":
		d = dirLeft
	case "BT":
		d = dirUp
	default:
		d = dirDown
	}

	g := newGraph(d)
	var stack []int
	for _, st := range statements[1:] {
		switch asciiLower(firstField(st)) {
		case "subgraph":
			if len(g.groups) >= maxGroups || len(stack) >= maxGroupDepth {
				return nil
			}
			id, label := parseSubgraphDecl(strings.TrimSpace(st[len("subgraph"):]))
			parent := -1
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			g.groups = append(g.groups, group{id: id, label: label, parent: parent})
			stack = append(stack, len(g.groups)-1)
			g.curGroup = stack[len(stack)-1]
			continue
		case "end":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			g.curGroup = -1
			if len(stack) > 0 {
				g.curGroup = stack[len(stack)-1]
			}
			continue
		case "classdef", "class", "style", "linkstyle", "click", "direction":
			continue
		}
		parseStatement(st, g)
		if g.overCap {
			return nil
		}
	}

	if len(g.nodes) == 0 {
		return nil
	}
	return g
}

// parseSubgraphDecl splits a subgraph declaration into (id, label)
// (mermaid.rs:261): a quoted title is both id (raw) and label (entities
// decoded); `id [label]` cleans the bracketed label; otherwise the whole
// rest serves as both.
func parseSubgraphDecl(rest string) (string, string) {
	if q, ok := strings.CutPrefix(rest, `"`); ok {
		if label, _, found := strings.Cut(q, `"`); found {
			return label, decodeHTMLEntities(label)
		}
	}
	if open := strings.Index(rest, "["); open >= 0 {
		id := strings.TrimSpace(rest[:open])
		label := cleanLabel(strings.TrimSpace(strings.TrimRight(rest[open+1:], "]")))
		if id != "" && label != "" {
			return id, label
		}
	}
	return rest, rest
}

// parseStatement parses one flowchart statement: a node group, then repeated
// link + node group pairs, pushing the fan-out cross product of edges
// (mermaid.rs:311). A statement failing node parse at position zero is
// silently ignored — the only lenient path.
func parseStatement(st string, g *graph) {
	chars := []rune(st)
	prev, i, ok := parseNodeGroup(chars, 0, g)
	if !ok {
		return
	}
	for {
		i = skipSpaces(chars, i)
		if i >= len(chars) {
			break
		}
		left, right, line, label, ni, ok := parseLink(chars, i)
		if !ok {
			break
		}
		i = skipSpaces(chars, ni)
		next, ni, ok := parseNodeGroup(chars, i, g)
		if !ok {
			break
		}
		i = ni
		for _, f := range prev {
			for _, t := range next {
				if len(g.edges) >= maxEdges {
					g.overCap = true
					return
				}
				// A reversed arrow (only the left end is an arrow) is stored
				// as a forward edge with swapped endpoints (mermaid.rs:339).
				from, to, headTo, headFrom := f, t, right, left
				if left == headArrow && right != headArrow {
					from, to, headTo, headFrom = t, f, headArrow, right
				}
				g.edges = append(g.edges, edge{
					from:     from,
					to:       to,
					label:    label,
					headTo:   headTo,
					headFrom: headFrom,
					line:     line,
				})
			}
		}
		prev = next
	}
}

// parseNodeGroup parses a node followed by any number of `& node` companions,
// returning the node indices in source order (mermaid.rs:359). A failing
// parse after `&` aborts the whole group, though earlier registrations stay.
func parseNodeGroup(chars []rune, start int, g *graph) ([]int, int, bool) {
	first, i, ok := parseNode(chars, start, g)
	if !ok {
		return nil, 0, false
	}
	nodes := []int{first}
	for {
		j := skipSpaces(chars, i)
		if j >= len(chars) || chars[j] != '&' {
			break
		}
		next, k, ok := parseNode(chars, j+1, g)
		if !ok {
			return nil, 0, false
		}
		nodes = append(nodes, next)
		i = k
	}
	return nodes, i, true
}

// parseNode parses an identifier with an optional shape bracket immediately
// after it and registers the node (mermaid.rs:389).
func parseNode(chars []rune, start int, g *graph) (int, int, bool) {
	i := skipSpaces(chars, start)
	idStart := i
	for i < len(chars) && isIDChar(chars[i]) {
		i++
	}
	if i == idStart {
		return 0, 0, false
	}
	id := string(chars[idStart:i])

	peek := func(k int) rune {
		if i+k < len(chars) {
			return chars[i+k]
		}
		return 0
	}
	sh := shapeRect
	var label *string
	after := i
	readInto := func(start int, closer string, s shape) {
		var text string
		sh, text, after = readShape(chars, start, closer, s)
		label = &text
	}
	switch peek(0) {
	case '[':
		switch peek(1) {
		case '[':
			readInto(i+2, "]]", shapeRect)
		case '(':
			readInto(i+2, ")]", shapeRound)
		default:
			readInto(i+1, "]", shapeRect)
		}
	case '(':
		switch peek(1) {
		case '(':
			readInto(i+2, "))", shapeRound)
		case '[':
			readInto(i+2, "])", shapeRound)
		default:
			readInto(i+1, ")", shapeRound)
		}
	case '{':
		if peek(1) == '{' {
			readInto(i+2, "}}", shapeDiamond)
		} else {
			readInto(i+1, "}", shapeDiamond)
		}
	case '>':
		readInto(i+1, "]", shapeRect)
	}

	idx, ok := g.nodeIndex(id, label, sh)
	if !ok {
		return 0, 0, false
	}
	return idx, after, true
}

// readShape reads bracketed label text up to closer and cleans it
// (mermaid.rs:436). Quote protection applies only when the first non-space
// char is a double quote; an unterminated shape consumes the rest of the
// statement.
func readShape(chars []rune, start int, closer string, sh shape) (shape, string, int) {
	cl := []rune(closer)
	quoted := false
	{
		j := start
		for j < len(chars) && (chars[j] == ' ' || chars[j] == '\t') {
			j++
		}
		quoted = j < len(chars) && chars[j] == '"'
	}
	var text []rune
	inQuotes := false
	i := start
	for i < len(chars) {
		c := chars[i]
		if quoted && c == '"' {
			inQuotes = !inQuotes
			text = append(text, c)
			i++
			continue
		}
		if !inQuotes && runesHavePrefix(chars[i:], cl) {
			return sh, cleanLabel(string(text)), i + len(cl)
		}
		text = append(text, c)
		i++
	}
	return sh, cleanLabel(string(text)), len(chars)
}

func runesHavePrefix(rs, prefix []rune) bool {
	if len(rs) < len(prefix) {
		return false
	}
	for i, p := range prefix {
		if rs[i] != p {
			return false
		}
	}
	return true
}

// isLinkChar reports whether c may appear in an edge operator (mermaid.rs:626).
func isLinkChar(c rune) bool {
	switch c {
	case '-', '.', '=', '<', '>':
		return true
	}
	return false
}

// parseLink parses an edge operator with optional heads and a pipe or inline
// label (mermaid.rs:630). An empty label string means unlabeled.
func parseLink(chars []rune, start int) (left, right head, line lineKind, label string, next int, ok bool) {
	i := skipSpaces(chars, start)
	left = headNone
	if i < len(chars) && (chars[i] == 'o' || chars[i] == 'x') &&
		i+1 < len(chars) && (chars[i+1] == '-' || chars[i+1] == '.' || chars[i+1] == '=') {
		if chars[i] == 'o' {
			left = headCircle
		} else {
			left = headCross
		}
		i++
	}
	opStart := i
	for i < len(chars) && isLinkChar(chars[i]) {
		i++
	}
	if i == opStart {
		return headNone, headNone, lineSolid, "", 0, false
	}
	op1 := string(chars[opStart:i])
	if left == headNone && strings.HasPrefix(op1, "<") {
		left = headArrow
	}
	line = lineKindOf(op1)
	right = headNone
	if strings.ContainsRune(op1, '>') {
		right = headArrow
	}
	if right == headNone {
		if h, ni, found := trailingHead(chars, i); found {
			right = h
			i = ni
		}
	}

	if i < len(chars) && chars[i] == '|' {
		i++
		lStart := i
		for i < len(chars) && chars[i] != '|' {
			i++
		}
		label = cleanLabel(string(chars[lStart:i]))
		if i < len(chars) && chars[i] == '|' {
			i++
		}
		return left, right, line, label, i, true
	}

	if right == headNone {
		textStart := skipSpaces(chars, i)
		j := textStart
		for j < len(chars) && !isLinkChar(chars[j]) {
			j++
		}
		if j < len(chars) && j > textStart &&
			(chars[j] == '-' || chars[j] == '.' || chars[j] == '=' || chars[j] == '>') {
			text := string(chars[textStart:j])
			op2Start := j
			for j < len(chars) && isLinkChar(chars[j]) {
				j++
			}
			op2 := string(chars[op2Start:j])
			right = headNone
			if strings.ContainsRune(op2, '>') {
				right = headArrow
			} else if h, nj, found := trailingHead(chars, j); found {
				j = nj
				right = h
			}
			// op2 upgrades the line style only when op1 was solid.
			if line == lineSolid {
				line = lineKindOf(op2)
			}
			return left, right, line, cleanLabel(text), j, true
		}
	}

	return left, right, line, "", i, true
}

// lineKindOf classifies an edge operator: `=` outranks `.` (mermaid.rs:711).
func lineKindOf(op string) lineKind {
	if strings.ContainsRune(op, '=') {
		return lineThick
	}
	if strings.ContainsRune(op, '.') {
		return lineDotted
	}
	return lineSolid
}

// trailingHead recognizes an `o`/`x` end marker, but only when followed by
// end-of-input, space, tab, `|`, `&`, or `;` (mermaid.rs:721) — `--order`
// keeps `order` as a node id.
func trailingHead(chars []rune, i int) (head, int, bool) {
	if i >= len(chars) {
		return headNone, 0, false
	}
	var h head
	switch chars[i] {
	case 'o':
		h = headCircle
	case 'x':
		h = headCross
	default:
		return headNone, 0, false
	}
	if i+1 >= len(chars) {
		return h, i + 1, true
	}
	switch chars[i+1] {
	case ' ', '\t', '|', '&', ';':
		return h, i + 1, true
	}
	return headNone, 0, false
}
