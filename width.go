// ABOUTME: Terminal display-width and identifier-character helpers used by all phases.
// ABOUTME: Widths follow Rust unicode-width semantics: control/unmeasurable 0, ambiguous narrow.
// Ports the width semantics of crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"unicode"

	"github.com/mattn/go-runewidth"
)

// widthCond pins ambiguous-width characters to narrow regardless of locale
// environment variables, matching the unicode-width crate's non-CJK width().
var widthCond = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

// charWidth returns the terminal display columns of r (mermaid.rs:50):
// control and unmeasurable characters are 0, combining marks are 0, CJK is 2.
func charWidth(r rune) int {
	return widthCond.RuneWidth(r)
}

// stringWidth returns the sum of charWidth over the runes of s, matching the
// unicode-width crate's str width used upstream.
func stringWidth(s string) int {
	w := 0
	for _, r := range s {
		w += charWidth(r)
	}
	return w
}

// isAlphanumeric matches Rust char::is_alphanumeric: the Alphabetic property
// (letters plus Other_Alphabetic) or any Unicode number category.
func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Other_Alphabetic, r) || unicode.IsNumber(r)
}

// isIDChar reports whether r may appear in a node identifier (mermaid.rs:385).
func isIDChar(r rune) bool {
	return isAlphanumeric(r) || r == '_'
}
