// ABOUTME: Framed raw-source fallback renderer plus its display-cell-safe line
// ABOUTME: chunking, word wrapping, and first-word title helpers.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"unicode"
)

// sourceLines splits like Rust str::lines: on '\n', dropping the final empty
// piece a trailing newline produces and stripping one trailing '\r' per line.
func sourceLines(src string) []string {
	lines := strings.Split(src, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// fallback frames the raw mermaid source in a rounded box titled with the
// source's first word (mermaid.rs:3506). Body lines are right-trimmed, leading
// blank lines dropped, and chunked to max(maxWidth-4, 8) columns when a width
// cap is set. FallbackTooWide appends the width hint below the box, wrapped to
// maxWidth itself; upstream styles the hint border+italic (mermaid.rs:3563),
// which maps to RoleBorder because Role carries no modifiers. maxWidth <= 0
// means unbounded.
func fallback(src string, maxWidth int, reason FallbackReason) Art {
	header := firstWord(src)
	title := " mermaid: " + header + " "
	limit := 0
	if maxWidth > 0 {
		limit = max(maxWidth-4, 8)
	}
	var body []string
	skippingBlank := true
	for _, raw := range sourceLines(src) {
		l := strings.TrimRightFunc(raw, unicode.IsSpace)
		if skippingBlank && l == "" {
			continue
		}
		skippingBlank = false
		body = append(body, chunkLine(l, limit)...)
	}
	contentW := stringWidth(title)
	for _, l := range body {
		contentW = max(contentW, stringWidth(l))
	}
	inner := contentW + 2

	var styled []Line
	var plain []string

	dashes := strings.Repeat("─", inner-stringWidth(title))
	styled = append(styled, Line{
		{Text: "╭", Role: RoleBorder},
		{Text: title, Role: RoleTitle},
		{Text: dashes + "╮", Role: RoleBorder},
	})
	plain = append(plain, "╭"+title+dashes+"╮")

	for _, line := range body {
		padding := strings.Repeat(" ", contentW-stringWidth(line))
		styled = append(styled, Line{
			{Text: "│ ", Role: RoleBorder},
			{Text: line, Role: RoleNodeText},
			{Text: padding + " │", Role: RoleBorder},
		})
		plain = append(plain, "│ "+line+padding+" │")
	}

	bottom := "╰" + strings.Repeat("─", inner) + "╯"
	styled = append(styled, Line{{Text: bottom, Role: RoleBorder}})
	plain = append(plain, bottom)

	if reason == FallbackTooWide {
		for _, chunk := range wrapWords(tooWideHint, maxWidth) {
			styled = append(styled, Line{{Text: chunk, Role: RoleBorder}})
			plain = append(plain, chunk)
		}
	}

	return Art{
		Lines:          styled,
		PlainLines:     plain,
		DiagramType:    header,
		Fallback:       true,
		FallbackReason: reason,
	}
}

// chunkLine hard-chunks line to at most limit display columns per piece
// without splitting UTF-8 sequences or wide display cells (mermaid.rs:3576).
// The early exit measures zero-width chars as 0 columns while the chunk loop
// floors them to 1 — a deliberate upstream mismatch. limit <= 0 means
// unbounded.
func chunkLine(line string, limit int) []string {
	if limit <= 0 {
		return []string{line}
	}
	if stringWidth(line) <= limit {
		return []string{line}
	}
	var out []string
	var cur []rune
	curW := 0
	for _, c := range line {
		cw := max(charWidth(c), 1)
		if curW+cw > limit && len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
			curW = 0
		}
		cur = append(cur, c)
		curW += cw
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

// wrapWords greedily word-wraps text on ASCII spaces to limit display
// columns, hard-chunking any over-wide word (mermaid.rs:3601). limit <= 0
// means unbounded.
func wrapWords(text string, limit int) []string {
	if limit <= 0 {
		return []string{text}
	}
	var lines []string
	cur := ""
	for _, word := range strings.Split(text, " ") {
		if word == "" {
			continue
		}
		switch {
		case cur == "":
			cur = word
		case stringWidth(cur)+1+stringWidth(word) <= limit:
			cur += " " + word
		default:
			lines = append(lines, cur)
			cur = word
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	var out []string
	for _, l := range lines {
		out = append(out, chunkLine(l, limit)...)
	}
	return out
}

// firstWord returns the first whitespace-separated token of src, or "diagram"
// for all-whitespace source (mermaid.rs:3627).
func firstWord(src string) string {
	for _, f := range strings.Fields(src) {
		return f
	}
	return "diagram"
}
