// ABOUTME: Sequence-diagram parser: participants, message operators, notes,
// ABOUTME: autonumber, and block dividers; entry point for sequence rendering.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"fmt"
	"strings"
	"unicode"
)

// seqHead is the arrowhead style of a sequence message (mermaid.rs:3018).
type seqHead uint8

const (
	seqHeadArrow seqHead = iota
	seqHeadCross
)

// seqOp is one entry of the message-operator table.
type seqOp struct {
	op     string
	dashed bool
	head   seqHead
}

// seqOps is the message-operator table, tried in this exact order at each
// scan position; at the first matching position the first matching table
// entry wins, so longer operators must precede their prefixes ("-->>"
// before "-->" before "->"). The async ops "--)"/"-)" render identically to
// "-->>"/"->>" (mermaid.rs:3007).
var seqOps = []seqOp{
	{"-->>", true, seqHeadArrow},
	{"->>", false, seqHeadArrow},
	{"--x", true, seqHeadCross},
	{"-x", false, seqHeadCross},
	{"--)", true, seqHeadArrow},
	{"-)", false, seqHeadArrow},
	{"-->", true, seqHeadArrow},
	{"->", false, seqHeadArrow},
}

// anchorKind says which participants a note attaches to (mermaid.rs:3024).
type anchorKind uint8

const (
	anchorOver anchorKind = iota
	anchorLeft
	anchorRight
)

// noteAnchor locates a note: Over spans participants a..b (normalized
// a <= b; a == b for a single participant); Left/Right sit beside
// participant a and leave b unused (mermaid.rs:3024).
type noteAnchor struct {
	kind anchorKind
	a, b int
}

// seqItemKind selects the seqItem variant (mermaid.rs:3030).
type seqItemKind uint8

const (
	seqItemMessage seqItemKind = iota
	seqItemNote
	seqItemDivider
)

// seqItem is one sequence event (mermaid.rs:3030). Messages use
// from/to/text/dashed/head, where text == "" means no text (upstream
// Option::None; the parser never produces an empty Some). Notes use
// anchor/text (text may be empty). Dividers — how loop/alt/else/end render,
// as full-width rules with no frames or nesting — use text.
type seqItem struct {
	kind     seqItemKind
	from, to int
	text     string
	dashed   bool
	head     seqHead
	anchor   noteAnchor
}

// sequence is a parsed sequence diagram: display labels in first-mention
// order, an id lookup index, and items in statement order (mermaid.rs:3047).
type sequence struct {
	labels []string
	index  map[string]int
	items  []seqItem
}

// participant returns the index for id, registering it on first mention.
// With hasLabel set, the display label is overwritten even for an already
// registered participant. Registration fails once maxNodes participants
// exist, which fails the whole parse (mermaid.rs:3054).
func (s *sequence) participant(id string, label string, hasLabel bool) (int, bool) {
	if i, ok := s.index[id]; ok {
		if hasLabel {
			s.labels[i] = label
		}
		return i, true
	}
	if len(s.labels) >= maxNodes {
		return 0, false
	}
	i := len(s.labels)
	s.index[id] = i
	if !hasLabel {
		label = id
	}
	s.labels = append(s.labels, label)
	return i, true
}

// firstToken returns the first whitespace-separated token of a trimmed
// statement (the whole statement when it contains no whitespace).
func firstToken(st string) string {
	if i := strings.IndexFunc(st, unicode.IsSpace); i >= 0 {
		return st[:i]
	}
	return st
}

// asciiLower lowercases ASCII letters only, mirroring Rust
// to_ascii_lowercase/eq_ignore_ascii_case; byte length is preserved.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// parseSequence parses sequenceDiagram source (mermaid.rs:3070). ok=false
// (any malformed statement, a missing operator, caps exceeded, or no
// participants) sends the source to the framed fallback.
func parseSequence(src string) (*sequence, bool) {
	var statements []string
	for _, line := range sourceLines(src) {
		statements = splitStatements(line, statements)
	}
	if len(statements) == 0 {
		return nil, false
	}
	if asciiLower(firstToken(statements[0])) != "sequencediagram" {
		return nil, false
	}

	seq := &sequence{index: make(map[string]int)}
	autonumber := false
	msgCount := 0
	// blocks tracks open blocks: true for labeled ones (loop/alt/...),
	// false for invisible rect/box blocks.
	var blocks []bool

	for _, st := range statements[1:] {
		first := firstToken(st)
		keyword := asciiLower(first)
		switch keyword {
		case "participant", "actor":
			rest := strings.TrimSpace(st[len(first):])
			if rest == "" {
				return nil, false
			}
			id, label, hasLabel := rest, "", false
			if before, after, found := strings.Cut(rest, " as "); found {
				id = strings.TrimSpace(before)
				label = cleanLabel(after)
				hasLabel = true
			}
			if _, ok := seq.participant(id, label, hasLabel); !ok {
				return nil, false
			}
		case "autonumber":
			// The token after autonumber is ignored, so "autonumber off"
			// still enables numbering (mermaid.rs:3107).
			autonumber = true
		case "activate", "deactivate", "create", "destroy", "title", "acctitle",
			"accdescr", "links", "link", "properties":
			// No-ops; notably "create participant D" does not register D
			// (mermaid.rs:3108).
		case "note":
			rest := strings.TrimSpace(st[len(first):])
			text, anchor, ok := parseNoteAnchor(rest, seq)
			if !ok {
				return nil, false
			}
			if len(seq.items) >= maxEdges {
				return nil, false
			}
			seq.items = append(seq.items, seqItem{kind: seqItemNote, anchor: anchor, text: text})
		case "loop", "alt", "opt", "par", "critical", "break", "else", "and", "option":
			if keyword == "else" || keyword == "and" || keyword == "option" {
				// Skipped when the innermost open block is not labeled —
				// no open block at all, or inside rect/box (mermaid.rs:3122).
				if len(blocks) == 0 || !blocks[len(blocks)-1] {
					continue
				}
			} else {
				blocks = append(blocks, true)
			}
			if len(seq.items) >= maxEdges {
				return nil, false
			}
			seq.items = append(seq.items, seqItem{kind: seqItemDivider, text: decodeHTMLEntities(st)})
		case "rect", "box":
			blocks = append(blocks, false)
		case "end":
			// Only a labeled block's end emits a divider; end on an empty
			// stack or closing a rect/box is silent (mermaid.rs:3140).
			if len(blocks) > 0 {
				labeled := blocks[len(blocks)-1]
				blocks = blocks[:len(blocks)-1]
				if labeled {
					if len(seq.items) >= maxEdges {
						return nil, false
					}
					seq.items = append(seq.items, seqItem{kind: seqItemDivider, text: "end"})
				}
			}
		default:
			msg, ok := parseSeqMessage(st, seq)
			if !ok {
				return nil, false
			}
			if autonumber {
				msgCount++
				if msg.text == "" {
					msg.text = fmt.Sprintf("%d.", msgCount)
				} else {
					msg.text = fmt.Sprintf("%d. %s", msgCount, msg.text)
				}
			}
			if len(seq.items) >= maxEdges {
				return nil, false
			}
			seq.items = append(seq.items, msg)
		}
	}

	if len(seq.labels) == 0 {
		return nil, false
	}
	return seq, true
}

// renderSequence is the sequenceDiagram entry in the render dispatch chain
// (mermaid.rs:82-91). A parse failure declines (matched=false) so the source
// falls through the chain; a matched parse that overflows the width or cell
// caps reports the reason for the framed fallback.
func renderSequence(src string, maxWidth int) (Art, FallbackReason, bool) {
	seq, ok := parseSequence(src)
	if !ok {
		return Art{}, FallbackNone, false
	}
	art, reason := layoutSequence(seq, maxWidth)
	if reason != FallbackNone {
		return Art{}, reason, true
	}
	return art, FallbackNone, true
}

// parseNoteAnchor parses the remainder of a note statement into its text and
// anchor, registering the anchored participants (mermaid.rs:3179). Keyword
// matching is ASCII-case-insensitive; id case is preserved. Comma ids beyond
// those the anchor kind uses are ignored.
func parseNoteAnchor(rest string, seq *sequence) (string, noteAnchor, bool) {
	lower := asciiLower(rest)
	var idsAndText string
	var kind anchorKind
	switch {
	case strings.HasPrefix(lower, "over "):
		idsAndText = rest[len("over "):]
		kind = anchorOver
	case strings.HasPrefix(lower, "left of "):
		idsAndText = rest[len("left of "):]
		kind = anchorLeft
	case strings.HasPrefix(lower, "right of "):
		idsAndText = rest[len("right of "):]
		kind = anchorRight
	default:
		return "", noteAnchor{}, false
	}
	ids, text, found := strings.Cut(idsAndText, ":")
	if !found {
		return "", noteAnchor{}, false
	}
	text = decodeHTMLEntities(strings.TrimSpace(text))
	var parts []string
	for _, p := range strings.Split(ids, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "", noteAnchor{}, false
	}
	a, ok := seq.participant(parts[0], "", false)
	if !ok {
		return "", noteAnchor{}, false
	}
	anchor := noteAnchor{kind: kind, a: a}
	if kind == anchorOver {
		b := a
		if len(parts) > 1 {
			if b, ok = seq.participant(parts[1], "", false); !ok {
				return "", noteAnchor{}, false
			}
		}
		anchor.a, anchor.b = min(a, b), max(a, b)
	}
	return text, anchor, true
}

// parseSeqMessage parses a message statement (mermaid.rs:3208). The operator
// scan walks rune positions left to right; the first position where any
// seqOps entry matches wins, and table order breaks ties at that position.
// Leading +/- activation shorthand after the operator is stripped. Both
// endpoints are registered, from first.
func parseSeqMessage(st string, seq *sequence) (seqItem, bool) {
	opPos := -1
	var op seqOp
	for pos := range st {
		for _, cand := range seqOps {
			if strings.HasPrefix(st[pos:], cand.op) {
				opPos, op = pos, cand
				break
			}
		}
		if opPos >= 0 {
			break
		}
	}
	if opPos < 0 {
		return seqItem{}, false
	}
	fromID := strings.TrimSpace(st[:opPos])
	if fromID == "" {
		return seqItem{}, false
	}
	rest := st[opPos+len(op.op):]
	rest = strings.TrimLeft(strings.TrimLeftFunc(rest, unicode.IsSpace), "+-")
	toID, text := "", ""
	if to, txt, found := strings.Cut(rest, ":"); found {
		toID = strings.TrimSpace(to)
		text = decodeHTMLEntities(strings.TrimSpace(txt))
	} else {
		toID = strings.TrimSpace(rest)
	}
	if toID == "" {
		return seqItem{}, false
	}
	from, ok := seq.participant(fromID, "", false)
	if !ok {
		return seqItem{}, false
	}
	to, ok := seq.participant(toID, "", false)
	if !ok {
		return seqItem{}, false
	}
	return seqItem{kind: seqItemMessage, from: from, to: to, text: text, dashed: op.dashed, head: op.head}, true
}
