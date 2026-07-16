// ABOUTME: Tests for the label cleaning pipeline and label wrapping/truncation,
// ABOUTME: porting the upstream unit tests plus Go-specific pipeline checks.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"testing"
)

// Ports decode_html_entities_covers_named_numeric_and_double_escape (mermaid.rs:3745).
func TestDecodeHTMLEntitiesCoversNamedNumericAndDoubleEscape(t *testing.T) {
	cases := []struct{ in, want string }{
		{"&lt;a&gt; &amp; &quot;x&quot; &apos;y&apos;", `<a> & "x" 'y'`},
		{"it&#39;s &#60;ok&#62;", "it's <ok>"},
		{"&#x3c;tag&#X3E; &#x27;q&#x27;", "<tag> 'q'"},
		// `&amp;lt;` must yield the literal `&lt;`, never `<`.
		{"&amp;lt;", "&lt;"},
		{"a &foo; b & c", "a &foo; b & c"},
		// Control chars (NUL collides with CONT, ESC injects ANSI) never decode.
		{"a&#27;b&#0;c", "a&#27;b&#0;c"},
		{"x&#x1b;y", "x&#x1b;y"},
	}
	for _, c := range cases {
		if got := decodeHTMLEntities(c.in); got != c.want {
			t.Errorf("decodeHTMLEntities(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Go-specific: the ';' must appear within entityLookahead chars after '&'.
func TestDecodeHTMLEntitiesLookaheadWindow(t *testing.T) {
	// 9-char body: ';' at index 10, inside the window.
	if got := decodeHTMLEntities("&#x000003c;"); got != "<" {
		t.Errorf("9-char entity body must decode: got %q", got)
	}
	// 10-char body: ';' at index 11, outside the window.
	if got := decodeHTMLEntities("&#x0000003c;"); got != "&#x0000003c;" {
		t.Errorf("10-char entity body must stay literal: got %q", got)
	}
}

// Ports wrap_label_breaks_long_identifier_on_boundary (mermaid.rs:3966).
func TestWrapLabelBreaksLongIdentifierOnBoundary(t *testing.T) {
	lines := wrapLabel("mark_filter_restore_context", wrapWidth, maxLines)
	// The first line ends on an identifier boundary, not a mid-segment slice.
	if !strings.HasSuffix(lines[0], "_") {
		t.Fatalf("first line must end on a boundary: %q", lines)
	}
	// Every break (all but the last line) lands on a boundary char.
	for _, line := range lines[:len(lines)-1] {
		if !strings.ContainsRune(labelBreakChars, rune(line[len(line)-1])) {
			t.Errorf("line must break on a boundary: %q", line)
		}
	}
	// Nothing is lost: the wrapped lines reconstruct the original word.
	if got := strings.Join(lines, ""); got != "mark_filter_restore_context" {
		t.Errorf("wrap must be lossless: %q", got)
	}
}

// Ports wrap_label_token_without_break_char_falls_back_per_char (mermaid.rs:3985).
func TestWrapLabelTokenWithoutBreakCharFallsBackPerChar(t *testing.T) {
	token := strings.Repeat("a", 40)
	lines := wrapLabel(token, wrapWidth, maxLines)
	// No boundary char -> per-char hard break across multiple lines.
	if len(lines) < 2 {
		t.Fatalf("must hard-break: %q", lines)
	}
	// 40 narrow chars fit in <= maxLines, so nothing is truncated or lost.
	if got := strings.Join(lines, ""); got != token {
		t.Errorf("wrap must be lossless: %q", got)
	}
}

// Ports wrap_label_mixed_boundary_then_no_boundary_tail (mermaid.rs:4005).
func TestWrapLabelMixedBoundaryThenNoBoundaryTail(t *testing.T) {
	token := "ab_" + strings.Repeat("c", 40)
	lines := wrapLabel(token, wrapWidth, maxLines)
	// The boundary is taken first ...
	if !strings.HasSuffix(lines[0], "_") {
		t.Fatalf("first break on boundary: %q", lines)
	}
	// ... then the long no-boundary tail falls back to a per-char break.
	perChar := false
	for _, l := range lines[1:] {
		if !strings.ContainsAny(l, labelBreakChars) {
			perChar = true
		}
	}
	if !perChar {
		t.Errorf("a later line must be a per-char break: %q", lines)
	}
	// 43 cols < maxLines*wrapWidth, so it must not truncate; fully lossless.
	if got := strings.Join(lines, ""); got != token {
		t.Errorf("wrap must be lossless: %q", got)
	}
}

// Ports wrap_label_boundary_breaking_still_truncates_at_max_lines (mermaid.rs:4023).
func TestWrapLabelBoundaryBreakingStillTruncatesAtMaxLines(t *testing.T) {
	parts := make([]string, 20)
	for i := range parts {
		parts[i] = "segment"
	}
	id := strings.Join(parts, "_")
	lines := wrapLabel(id, wrapWidth, maxLines)
	// The identifier far exceeds maxLines*wrapWidth, so it truncates ...
	if len(lines) != maxLines {
		t.Fatalf("want exactly %d lines: %q", maxLines, lines)
	}
	// ... with the ellipsis still on the final line.
	if !strings.HasSuffix(lines[len(lines)-1], "…") {
		t.Errorf("truncation must keep the ellipsis: %q", lines)
	}
}

// Go-specific wrap_label edge cases.
func TestWrapLabelEmptyProducesSingleEmptyLine(t *testing.T) {
	for _, in := range []string{"", "   ", "\t \n"} {
		lines := wrapLabel(in, wrapWidth, maxLines)
		if len(lines) != 1 || lines[0] != "" {
			t.Errorf("wrapLabel(%q) = %q, want [\"\"]", in, lines)
		}
	}
}

func TestWrapLabelWideGlyphsBreakOnDisplayColumns(t *testing.T) {
	token := strings.Repeat("日本語", 5) // 15 glyphs, 30 columns
	lines := wrapLabel(token, wrapWidth, maxLines)
	if len(lines) != 2 {
		t.Fatalf("want 2 lines: %q", lines)
	}
	if w := stringWidth(lines[0]); w != 24 {
		t.Errorf("first line must fill 24 columns, got %d: %q", w, lines[0])
	}
	if got := strings.Join(lines, ""); got != token {
		t.Errorf("wrap must be lossless: %q", got)
	}
}

// wrap_label deliberately measures per-char widths as max(charWidth, 1) while
// whole words use the plain string width where zero-width chars count 0
// (mermaid.rs:2622 vs :2627); the chunker therefore treats combining marks as
// one column each.
func TestWrapLabelDeliberateWidthMismatch(t *testing.T) {
	pair := "a\u0301" // display width 1, per-char chunk width 2
	token := strings.Repeat(pair, 25)
	if w := stringWidth(token); w != 25 {
		t.Fatalf("precondition: token display width = %d, want 25", w)
	}
	lines := wrapLabel(token, wrapWidth, maxLines)
	if lines[0] != strings.Repeat(pair, 12) {
		t.Errorf("chunk must break after 12 pairs (24 chunk columns): %q", lines[0])
	}
	if got := strings.Join(lines, ""); got != token {
		t.Errorf("wrap must be lossless: %q", got)
	}
}

// Go-specific fit_label checks (upstream exercises fit_label only via layout).
func TestFitLabel(t *testing.T) {
	cases := []struct {
		label string
		inner int
		want  string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"hello", 4, "hel…"},
		{"日本語", 6, "日本語"},
		{"日本語", 4, "日…"},
		{"", 0, ""},
		// inner == 0 still emits the ellipsis (width 1 > inner).
		{"abc", 0, "…"},
	}
	for _, c := range cases {
		if got := fitLabel(c.label, c.inner); got != c.want {
			t.Errorf("fitLabel(%q, %d) = %q, want %q", c.label, c.inner, got, c.want)
		}
	}
	// Zero-width chars cost 0 here (no max(1) floor, mermaid.rs:2699).
	marks := "b\u0301\u0301\u0301"
	if got := fitLabel("a"+marks+"cd", 3); got != "a"+marks+"…" {
		t.Errorf("zero-width chars must not consume columns: %q", got)
	}
}

// Go-specific clean_label pipeline checks. The upstream equivalents assert the
// same expectations through parse_graph (mermaid.rs:3671-3743); the render-path
// versions are ported with the flowchart slice.
func TestCleanLabelStripsFormattingTags(t *testing.T) {
	if got := cleanLabel(`"<b>Bold</b> and <i>italic</i>"`); got != "Bold and italic" {
		t.Errorf("got %q", got)
	}
}

func TestCleanLabelBrTagBecomesSpace(t *testing.T) {
	if got := cleanLabel(`"Line1<br/>Line2<br>Line3"`); got != "Line1 Line2 Line3" {
		t.Errorf("got %q", got)
	}
}

func TestCleanLabelMarkdownStringStripsBoldItalicAndCode(t *testing.T) {
	cases := []struct{ in, want string }{
		{"\"`**Start** here`\"", "Start here"},
		{"\"`Save to **database**`\"", "Save to database"},
		{"\"`**Done!**`\"", "Done!"},
		{"\"`_italic_ uses `vocab_size` with __all__`\"", "italic uses vocab_size with all"},
	}
	for _, c := range cases {
		if got := cleanLabel(c.in); got != c.want {
			t.Errorf("cleanLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCleanLabelPlainTextKeepsUnderscoresAndBrackets(t *testing.T) {
	if got := cleanLabel(`"[ 464, 3797 ] seq_len d_model"`); got != "[ 464, 3797 ] seq_len d_model" {
		t.Errorf("got %q", got)
	}
}

func TestCleanLabelCodeAndSpanTagsAreStripped(t *testing.T) {
	if got := cleanLabel(`"<code>vocab_size</code> <span style="color:red">x</span>"`); got != "vocab_size x" {
		t.Errorf("got %q", got)
	}
}

func TestCleanLabelBareAngleBracketsAreKept(t *testing.T) {
	if got := cleanLabel(`"a < b and c > d"`); got != "a < b and c > d" {
		t.Errorf("got %q", got)
	}
}

func TestCleanLabelGenericTypesAreNotStrippedAsHTML(t *testing.T) {
	cases := []struct{ in, want string }{
		{`"Returns Vec<String>"`, "Returns Vec<String>"},
		{`"Option<i32> for <id>"`, "Option<i32> for <id>"},
	}
	for _, c := range cases {
		if got := cleanLabel(c.in); got != c.want {
			t.Errorf("cleanLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Tags are stripped before entities decode, so a decoded `<b>` survives as text.
func TestCleanLabelDecodesEntitiesAfterTagStripping(t *testing.T) {
	if got := cleanLabel("&lt;b&gt;"); got != "<b>" {
		t.Errorf("got %q", got)
	}
}

func TestCleanLabelQuoteStripping(t *testing.T) {
	cases := []struct{ in, want string }{
		{`"hi"`, "hi"},
		{"'hi'", "hi"},
		{`"hi'`, `"hi'`}, // mismatched pair stays literal
		{`"hi`, `"hi`},   // prefix only stays literal
		{`""`, ""},       // empty pair strips to nothing
		{`" spaced "`, "spaced"},
	}
	for _, c := range cases {
		if got := cleanLabel(c.in); got != c.want {
			t.Errorf("cleanLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestStripHTMLTagsEdgeCases(t *testing.T) {
	cases := []struct{ in, want string }{
		{"<div>x</div>", "<div>x</div>"}, // unknown tags kept verbatim
		{"a <b attr=1>c", "a c"},         // attributes discarded with the tag
		{"<b", "<b"},                     // no closing '>' -> literal
		{"a < b", "a < b"},               // bare '<' -> literal
		{"<<b>", "<"},                    // '<' before a tag stays literal
		{"<br>", " "},
		{"</br>", " "},
		{"<br/>", " "},
		{"<br anything>", " "},
		{"<B>x</B>", "x"}, // tag names are case-insensitive
	}
	for _, c := range cases {
		if got := stripHTMLTags(c.in); got != c.want {
			t.Errorf("stripHTMLTags(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestStripMarkdownPreservesSnakeCaseInteriors(t *testing.T) {
	cases := []struct{ in, want string }{
		{"**bold**", "bold"},
		{"__all__", "all"},
		{"_italic_", "italic"},
		{"snake_case", "snake_case"},
		{"`code`", "code"},
		{"a*b", "a*b"}, // '*' between alphanumerics is kept
		{"*a b*", "a b"},
	}
	for _, c := range cases {
		if got := stripMarkdown(c.in); got != c.want {
			t.Errorf("stripMarkdown(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Deliberate divergence from the pinned upstream (PORTING.md §7): a literal
// \n escape in a label is a line break, since upstream offers no multi-line
// label mechanism at all (<br> strips to a space). Repo issue #1.
func TestWrapLabelSplitsOnEscapedNewline(t *testing.T) {
	cases := []struct {
		name  string
		label string
		want  []string
	}{
		{"single break", `First line\nsecond line`, []string{"First line", "second line"}},
		{"multiple breaks", `a\nb\nc`, []string{"a", "b", "c"}},
		{"empty segment keeps blank line", `a\n\nb`, []string{"a", "", "b"}},
		{"no escape unchanged", "plain label", []string{"plain label"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := wrapLabel(tc.label, wrapWidth, maxLines)
			if len(got) != len(tc.want) {
				t.Fatalf("wrapLabel(%q) = %q, want %q", tc.label, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("line %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestWrapLabelEscapedNewlineSegmentsStillWrap(t *testing.T) {
	// A long segment after a \n break still word-wraps within the width.
	lines := wrapLabel(`short\nthis segment is far too long for one line`, 12, maxLines)
	if lines[0] != "short" {
		t.Fatalf("first segment must stand alone: %q", lines)
	}
	if len(lines) < 3 {
		t.Fatalf("long segment must wrap into more lines: %q", lines)
	}
}

func TestWrapLabelEscapedNewlineRespectsMaxLines(t *testing.T) {
	lines := wrapLabel(`a\nb\nc\nd\ne\nf`, wrapWidth, maxLines)
	if len(lines) != maxLines {
		t.Fatalf("cap must hold: got %d lines %q", len(lines), lines)
	}
	last := lines[len(lines)-1]
	if !strings.HasSuffix(last, "…") {
		t.Errorf("capped last line must be ellipsized: %q", last)
	}
}
