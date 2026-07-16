// ABOUTME: Statement-splitting primitives shared by all diagram parsers:
// ABOUTME: semicolon separation, %% comments, and double-quote protection.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import "strings"

// splitStatements appends the statements found in one source line to out and
// returns the extended slice (mermaid.rs:278). Semicolons separate
// statements, `%%` starts a comment that drops the rest of the line, and a
// double-quoted region protects both — quote characters are kept in the
// statement text. Statements are trimmed; empty ones are dropped.
func splitStatements(line string, out []string) []string {
	var cur strings.Builder
	inQuotes := false
	rs := []rune(line)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if inQuotes {
			if c == '"' {
				inQuotes = false
			}
			cur.WriteRune(c)
			continue
		}
		switch {
		case c == '"':
			inQuotes = true
			cur.WriteRune(c)
		case c == '%' && i+1 < len(rs) && rs[i+1] == '%':
			return flushStatement(&cur, out)
		case c == ';':
			out = flushStatement(&cur, out)
		default:
			cur.WriteRune(c)
		}
	}
	return flushStatement(&cur, out)
}

// flushStatement appends cur's trimmed content to out when non-empty, resets
// cur, and returns the extended slice (mermaid.rs:303).
func flushStatement(cur *strings.Builder, out []string) []string {
	trimmed := strings.TrimSpace(cur.String())
	if trimmed != "" {
		out = append(out, trimmed)
	}
	cur.Reset()
	return out
}

// skipSpaces returns the first index at or after i that is not a space or
// tab (mermaid.rs:378).
func skipSpaces(chars []rune, i int) int {
	for i < len(chars) && (chars[i] == ' ' || chars[i] == '\t') {
		i++
	}
	return i
}
