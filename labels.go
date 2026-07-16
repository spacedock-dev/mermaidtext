// ABOUTME: Label cleaning pipeline: HTML tag stripping, entity decoding, markdown
// ABOUTME: stripping, plus display-width wrapping and truncation of label text.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strconv"
	"strings"
)

// stripSurrounding removes one matching pair of q from both ends of s; both
// the prefix and the suffix must be present.
func stripSurrounding(s string, q byte) (string, bool) {
	if len(s) >= 2 && s[0] == q && s[len(s)-1] == q {
		return s[1 : len(s)-1], true
	}
	return "", false
}

// cleanLabel normalizes bracketed label text (mermaid.rs:471): strip HTML
// tags, then one matching pair of double or single quotes, then markdown
// markers for backtick-wrapped text, then decode HTML entities. Tags are
// stripped before decoding so `<b>` is removed as markup while `&lt;b&gt;`
// survives as a literal `<b>`; the single decode covers both paths.
func cleanLabel(raw string) string {
	stripped := stripHTMLTags(strings.TrimSpace(raw))
	trimmed := strings.TrimSpace(stripped)
	unquoted := trimmed
	if t, ok := stripSurrounding(trimmed, '"'); ok {
		unquoted = t
	} else if t, ok := stripSurrounding(trimmed, '\''); ok {
		unquoted = t
	}
	unquoted = strings.TrimSpace(unquoted)
	text := unquoted
	if inner, ok := stripSurrounding(unquoted, '`'); ok {
		text = stripMarkdown(strings.TrimSpace(inner))
	}
	return decodeHTMLEntities(text)
}

// decodeHTMLEntities decodes named and numeric HTML entities in a single,
// non-rescanning pass (mermaid.rs:497). The ';' must appear within
// entityLookahead chars after '&' or the '&' stays literal.
func decodeHTMLEntities(s string) string {
	if !strings.ContainsRune(s, '&') {
		return s
	}
	chars := []rune(s)
	var out strings.Builder
	out.Grow(len(s))
	i := 0
	for i < len(chars) {
		if chars[i] != '&' {
			out.WriteRune(chars[i])
			i++
			continue
		}
		// Scan window (includes the terminating ';') so a stray '&' or
		// over-long run stays literal.
		hi := min(i+1+entityLookahead, len(chars))
		semi := -1
		for j := i + 1; j < hi; j++ {
			if chars[j] == ';' {
				semi = j
				break
			}
		}
		decoded := false
		if semi >= 0 {
			if c, ok := decodeEntityBody(string(chars[i+1 : semi])); ok {
				// Resume past the ';'; the single pass never re-scans emitted
				// text, so `&amp;lt;` decodes to the literal `&lt;` rather
				// than to `<`.
				out.WriteRune(c)
				i = semi + 1
				decoded = true
			}
		}
		if !decoded {
			out.WriteRune('&')
			i++
		}
	}
	return out.String()
}

// decodeEntityBody decodes the text between '&' and ';' (mermaid.rs:533).
// Control characters never decode: NUL collides with the CONT sentinel and
// ESC would inject ANSI into scrollback.
func decodeEntityBody(body string) (rune, bool) {
	switch body {
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "amp":
		return '&', true
	case "quot":
		return '"', true
	case "apos":
		return '\'', true
	}
	num, ok := strings.CutPrefix(body, "#")
	if !ok {
		return 0, false
	}
	base := 10
	if hex := strings.TrimPrefix(num, "x"); hex != num {
		num, base = hex, 16
	} else if hex := strings.TrimPrefix(num, "X"); hex != num {
		num, base = hex, 16
	}
	// Rust's u32 parsing accepts one optional leading '+'.
	num = strings.TrimPrefix(num, "+")
	code, err := strconv.ParseUint(num, base, 32)
	if err != nil {
		return 0, false
	}
	r := rune(code)
	if code > 0x10FFFF || (code >= 0xD800 && code <= 0xDFFF) {
		return 0, false
	}
	if isControl(r) {
		return 0, false
	}
	return r, true
}

// isControl matches Rust char::is_control: the Unicode Cc category only.
func isControl(r rune) bool {
	return r < 0x20 || (r >= 0x7F && r <= 0x9F)
}

// stripMarkdown removes backtick/emphasis markers from markdown-string labels
// (mermaid.rs:552): all backticks, then "**" and "__" pairs, then lone '*'
// and '_' unless they sit between two alphanumerics (preserving snake_case).
func stripMarkdown(s string) string {
	noCode := strings.Map(func(r rune) rune {
		if r == '`' {
			return -1
		}
		return r
	}, s)
	noStrong := strings.ReplaceAll(strings.ReplaceAll(noCode, "**", ""), "__", "")
	chars := []rune(noStrong)
	out := make([]rune, 0, len(chars))
	for i, c := range chars {
		if (c == '*' || c == '_') &&
			!(i > 0 && isAlphanumeric(chars[i-1]) && i+1 < len(chars) && isAlphanumeric(chars[i+1])) {
			continue
		}
		out = append(out, c)
	}
	return strings.TrimSpace(string(out))
}

// htmlFormatTags are the only tag names stripped from labels (mermaid.rs:570).
var htmlFormatTags = []string{
	"b", "strong", "i", "em", "u", "s", "strike", "del", "ins", "mark", "small", "big", "sub",
	"sup", "code", "kbd", "samp", "var", "tt", "span", "font", "q", "abbr", "cite", "pre",
}

func isHTMLFormatTag(name string) bool {
	for _, t := range htmlFormatTags {
		if name == t {
			return true
		}
	}
	return false
}

// stripHTMLTags removes known formatting tags and turns <br> variants into a
// single space; unknown or malformed tags stay literal (mermaid.rs:575).
func stripHTMLTags(s string) string {
	chars := []rune(s)
	var out strings.Builder
	out.Grow(len(s))
	i := 0
	for i < len(chars) {
		if chars[i] == '<' {
			if name, end, ok := htmlTagAt(chars, i); ok {
				lower := strings.ToLower(name)
				if lower == "br" {
					out.WriteRune(' ')
					i = end
					continue
				}
				if isHTMLFormatTag(lower) {
					i = end
					continue
				}
			}
		}
		out.WriteRune(chars[i])
		i++
	}
	return out.String()
}

// htmlTagAt parses a well-formed tag at chars[start] == '<': an optional '/',
// a non-empty ASCII-alphanumeric name, then anything except '<' up to '>'.
// Returns the name and the index just past '>' (mermaid.rs:600).
func htmlTagAt(chars []rune, start int) (string, int, bool) {
	i := start + 1
	if i < len(chars) && chars[i] == '/' {
		i++
	}
	nameStart := i
	for i < len(chars) && isASCIIAlphanumeric(chars[i]) {
		i++
	}
	if i == nameStart {
		return "", 0, false
	}
	name := string(chars[nameStart:i])
	for i < len(chars) && chars[i] != '>' {
		if chars[i] == '<' {
			return "", 0, false
		}
		i++
	}
	if i < len(chars) && chars[i] == '>' {
		return name, i + 1, true
	}
	return "", 0, false
}

func isASCIIAlphanumeric(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// wrapLabel wraps label text to at most width display columns per line and at
// most maxLinesCap lines, truncating overflow with an ellipsis
// (mermaid.rs:2620). Per-char chunk widths floor at 1 column while whole-word
// widths count zero-width chars as 0 — a deliberate upstream mismatch.
// A literal `\n` escape is a hard line break — a deliberate divergence from
// the pinned upstream, which renders the two characters (PORTING.md §7).
func wrapLabel(label string, width, maxLinesCap int) []string {
	var lines []string
	for _, segment := range strings.Split(label, `\n`) {
		lines = append(lines, wrapSegment(segment, width)...)
	}
	if len(lines) > maxLinesCap {
		lines = lines[:maxLinesCap]
		target := max(width-1, 1)
		var s strings.Builder
		sw := 0
		for _, ch := range lines[len(lines)-1] {
			cw := max(charWidth(ch), 1)
			if sw+cw > target {
				break
			}
			s.WriteRune(ch)
			sw += cw
		}
		s.WriteRune('…')
		lines[len(lines)-1] = s.String()
	}
	return lines
}

// wrapSegment word-wraps one break-free segment to width columns, always
// returning at least one (possibly empty) line.
func wrapSegment(label string, width int) []string {
	if width < 1 {
		width = 1
	}
	charW := func(r rune) int {
		return max(charWidth(r), 1)
	}
	var lines []string
	cur := ""
	curW := 0
	for _, word := range strings.Fields(label) {
		ww := stringWidth(word)
		switch {
		case ww > width:
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
			}
			chunk := ""
			chunkW := 0
			for _, ch := range word {
				cw := charW(ch)
				if chunkW+cw > width && chunk != "" {
					// Prefer breaking after the last identifier boundary so a
					// long token is not sliced mid-segment; fall back to a
					// per-char break.
					carry := ""
					if p := strings.LastIndexAny(chunk, labelBreakChars); p >= 0 {
						carry = chunk[p+1:]
						chunk = chunk[:p+1]
					}
					lines = append(lines, chunk)
					chunkW = 0
					for _, cc := range carry {
						chunkW += charW(cc)
					}
					chunk = carry
				}
				chunk += string(ch)
				chunkW += cw
			}
			cur = chunk
			curW = chunkW
		case cur == "":
			cur = word
			curW = ww
		case curW+1+ww <= width:
			cur += " " + word
			curW += 1 + ww
		default:
			lines = append(lines, cur)
			cur = word
			curW = ww
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

// fitLabel truncates label to inner display columns, reserving one column for
// the ellipsis (mermaid.rs:2692). Zero-width chars cost nothing here.
func fitLabel(label string, inner int) string {
	if stringWidth(label) <= inner {
		return label
	}
	var out strings.Builder
	used := 0
	for _, c := range label {
		cw := charWidth(c)
		if used+cw+1 > inner {
			break
		}
		out.WriteRune(c)
		used += cw
	}
	out.WriteRune('…')
	return out.String()
}
