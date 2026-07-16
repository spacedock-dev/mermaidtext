// ABOUTME: Tests for the Render entry point: blank input, fallback dispatch,
// ABOUTME: styled/plain parity, determinism, and UTF-8 validity of output.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// assertSpanPlainParity checks the API invariant: concatenating each styled
// line's span texts equals the corresponding plain line.
func assertSpanPlainParity(t *testing.T, art Art) {
	t.Helper()
	if len(art.Lines) != len(art.PlainLines) {
		t.Fatalf("styled/plain line counts differ: %d vs %d", len(art.Lines), len(art.PlainLines))
	}
	for i, line := range art.Lines {
		var b strings.Builder
		for _, span := range line {
			b.WriteString(span.Text)
		}
		if b.String() != art.PlainLines[i] {
			t.Errorf("line %d: spans %q != plain %q", i, b.String(), art.PlainLines[i])
		}
	}
}

// renderAt mirrors the upstream test helper's use of render with a width cap.
func renderAt(t *testing.T, src string, width int) Art {
	t.Helper()
	art, ok := Render(src, Options{MaxWidth: width})
	if !ok {
		t.Fatalf("Render returned ok=false for %q", src)
	}
	assertSpanPlainParity(t, art)
	return art
}

// plain mirrors the upstream plain() helper: max width 120, lines joined
// with \n (mermaid.rs:3649).
func plain(t *testing.T, src string) string {
	t.Helper()
	return strings.Join(renderAt(t, src, 120).PlainLines, "\n")
}

// Ports unsupported_diagram_uses_fallback_box (mermaid.rs:3905).
func TestUnsupportedDiagramUsesFallbackBox(t *testing.T) {
	out := plain(t, "gantt\n title Plan\n section A\n task :a1, 2024-01-01, 30d")
	if !strings.Contains(out, "mermaid: gantt") {
		t.Errorf("%s", out)
	}
	if !strings.Contains(out, "Plan") {
		t.Errorf("%s", out)
	}
}

// Ports blank_source_returns_none (mermaid.rs:3912).
func TestBlankSourceReturnsNotOK(t *testing.T) {
	if _, ok := Render("   \n  ", Options{MaxWidth: 80}); ok {
		t.Error("whitespace-only input must produce nothing, not a fallback box")
	}
}

// Ports unsupported_diagram_fallback_not_flagged_too_wide (mermaid.rs:4185).
func TestUnsupportedDiagramFallbackNotFlaggedTooWide(t *testing.T) {
	out := plain(t, "gantt\n title Plan\n section A\n task :a1, 2024-01-01, 30d")
	if !strings.Contains(out, "mermaid: gantt") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "too wide") {
		t.Errorf("unsupported type is not a width problem:\n%s", out)
	}
}

// Ports fallback_styled_and_plain_widths_match (mermaid.rs:4112, ADAPT:
// Ratatui spans become Role spans; the width/rectangularity invariant is
// unchanged).
func TestFallbackStyledAndPlainWidthsMatch(t *testing.T) {
	art := renderAt(t, "gantt\n title Plan\n a\n", 120)
	if len(art.Lines) != len(art.PlainLines) {
		t.Fatalf("line counts differ")
	}
	frameW := stringWidth(art.PlainLines[0])
	for i, styled := range art.Lines {
		styledW := 0
		for _, span := range styled {
			styledW += stringWidth(span.Text)
		}
		if styledW != stringWidth(art.PlainLines[i]) {
			t.Errorf("row %d: styled/plain widths diverge", i)
		}
		if stringWidth(art.PlainLines[i]) != frameW {
			t.Errorf("row %d: fallback box must be rectangular", i)
		}
	}
}

// Ports fallback_wraps_long_lines_to_max_width (mermaid.rs:4382).
func TestFallbackWrapsLongLinesToMaxWidth(t *testing.T) {
	art := renderAt(t, "gantt\n title a very long line that should wrap inside the fallback box nicely", 40)
	out := art.PlainLines
	joined := strings.Join(out, "\n")
	for _, l := range out {
		if stringWidth(l) > 40 {
			t.Errorf("line exceeds 40 columns:\n%s", joined)
		}
	}
	for _, line := range out[1 : len(out)-1] {
		if !strings.HasPrefix(line, "│") || !strings.HasSuffix(line, "│") {
			t.Errorf("body rows keep both borders: %q", line)
		}
	}
	if !strings.Contains(joined, "nicely") {
		t.Errorf("%s", joined)
	}
}

// Go-specific: fallback metadata surfaced through Render.
func TestRenderFallbackMetadata(t *testing.T) {
	art := renderAt(t, "gantt\n title Plan", 80)
	if !art.Fallback {
		t.Error("Fallback must be true")
	}
	if art.FallbackReason != FallbackUnsupported {
		t.Errorf("FallbackReason = %d, want FallbackUnsupported", art.FallbackReason)
	}
	if art.DiagramType != "gantt" {
		t.Errorf("DiagramType = %q, want %q", art.DiagramType, "gantt")
	}
}

// Go-specific: MaxWidth <= 0 is unbounded — long source lines are not chunked.
func TestRenderUnboundedWidthDoesNotChunk(t *testing.T) {
	long := "gantt\n " + strings.Repeat("word ", 40)
	for _, width := range []int{0, -5} {
		art := renderAt(t, long, width)
		if len(art.PlainLines) != 4 {
			t.Errorf("width %d: want 4 rows (top, gantt, one unchunked body line, bottom), got %d:\n%s",
				width, len(art.PlainLines), strings.Join(art.PlainLines, "\n"))
		}
		if w := stringWidth(art.PlainLines[2]); w < 200 {
			t.Errorf("width %d: body line must stay unchunked, width %d", width, w)
		}
	}
}

// Go-specific: identical source and options give byte-identical output.
func TestRenderDeterministic(t *testing.T) {
	src := "gantt\n title Plan\n section A\n task :a1, 2024-01-01, 30d"
	a := renderAt(t, src, 40)
	b := renderAt(t, src, 40)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("renders differ:\n%#v\n%#v", a, b)
	}
}

// Go-specific: every output line and span is valid UTF-8.
func TestRenderOutputValidUTF8(t *testing.T) {
	srcs := []string{
		"gantt\n title Plan",
		"gantt\n 日本語テキストが長い行に含まれるとチャンクされます",
		"pie\n \"a\" : 1",
	}
	for _, src := range srcs {
		for _, width := range []int{0, 10, 40, 120} {
			art := renderAt(t, src, width)
			for _, l := range art.PlainLines {
				if !utf8.ValidString(l) {
					t.Errorf("invalid UTF-8 plain line %q (src %q width %d)", l, src, width)
				}
			}
			for _, line := range art.Lines {
				for _, span := range line {
					if !utf8.ValidString(span.Text) {
						t.Errorf("invalid UTF-8 span %q (src %q width %d)", span.Text, src, width)
					}
				}
			}
		}
	}
}
