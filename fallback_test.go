// ABOUTME: Tests for the framed-source fallback renderer and its chunking,
// ABOUTME: word-wrapping, and first-word helpers.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"reflect"
	"strings"
	"testing"
)

func TestChunkLine(t *testing.T) {
	cases := []struct {
		line  string
		limit int
		want  []string
	}{
		{"hello", 0, []string{"hello"}},
		{"hello", -1, []string{"hello"}},
		{"hello", 8, []string{"hello"}},
		{"hello", 3, []string{"hel", "lo"}},
		{"", 5, []string{""}},
		// Wide glyphs never split mid-cell.
		{"日本語", 3, []string{"日", "本", "語"}},
		{"日本語", 4, []string{"日本", "語"}},
	}
	for _, c := range cases {
		if got := chunkLine(c.line, c.limit); !reflect.DeepEqual(got, c.want) {
			t.Errorf("chunkLine(%q, %d) = %q, want %q", c.line, c.limit, got, c.want)
		}
	}
}

// The early exit measures zero-width chars as 0 columns while the chunk loop
// floors them to 1 (mermaid.rs:3580 vs :3587) — a deliberate mismatch.
func TestChunkLineZeroWidthMismatch(t *testing.T) {
	narrow := "a" + strings.Repeat("\u0301", 10)
	if got := chunkLine(narrow, 8); !reflect.DeepEqual(got, []string{narrow}) {
		t.Errorf("display width 1 fits the limit: %q", got)
	}
	mixed := "aaaa\u0301bbbb"
	want := []string{"aaaa", "\u0301bbb", "b"}
	if got := chunkLine(mixed, 4); !reflect.DeepEqual(got, want) {
		t.Errorf("chunkLine(%q, 4) = %q, want %q", mixed, got, want)
	}
}

func TestWrapWords(t *testing.T) {
	cases := []struct {
		text  string
		limit int
		want  []string
	}{
		{"a bb ccc", 4, []string{"a bb", "ccc"}},
		{"abcdefgh xy", 4, []string{"abcd", "efgh", "xy"}},
		{"a  b", 3, []string{"a b"}}, // repeated spaces collapse
		{"x", 0, []string{"x"}},
	}
	for _, c := range cases {
		if got := wrapWords(c.text, c.limit); !reflect.DeepEqual(got, c.want) {
			t.Errorf("wrapWords(%q, %d) = %q, want %q", c.text, c.limit, got, c.want)
		}
	}
}

func TestFirstWord(t *testing.T) {
	cases := []struct{ in, want string }{
		{"flowchart LR\n x", "flowchart"},
		{"  gantt stuff", "gantt"},
		{"  \n\t ", "diagram"},
		{"", "diagram"},
	}
	for _, c := range cases {
		if got := firstWord(c.in); got != c.want {
			t.Errorf("firstWord(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTooWideHintText(t *testing.T) {
	want := "This diagram is too wide to display here — open the image to view it in full."
	if tooWideHint != want {
		t.Errorf("tooWideHint = %q, want %q", tooWideHint, want)
	}
}

// The width hint appears below the box only for the too-wide reason, wrapped
// to the full max width and role-tagged as border (upstream renders it
// border+italic, mermaid.rs:3563; Role carries no modifiers). The upstream
// render-path assertions (too_wide_fallback_appends_hint_below_box,
// mermaid.rs:4147) are ported with the flowchart slice, which can trigger
// Oversize::Width through Render.
func TestFallbackTooWideAppendsHint(t *testing.T) {
	src := "flowchart LR\n  stuff"
	art := fallback(src, 40, FallbackTooWide)
	if !art.Fallback || art.FallbackReason != FallbackTooWide {
		t.Fatalf("metadata: %+v", art)
	}
	if art.DiagramType != "flowchart" {
		t.Errorf("DiagramType = %q", art.DiagramType)
	}
	wantHint := []string{
		"This diagram is too wide to display here",
		"— open the image to view it in full.",
	}
	n := len(art.PlainLines)
	if n < 3 || !reflect.DeepEqual(art.PlainLines[n-2:], wantHint) {
		t.Fatalf("plain lines = %q, want hint tail %q", art.PlainLines, wantHint)
	}
	bottom := -1
	for i, l := range art.PlainLines {
		if strings.Contains(l, "╰") {
			bottom = i
		}
	}
	if bottom == -1 || bottom >= n-2 {
		t.Errorf("hint must sit below the box bottom (bottom=%d)", bottom)
	}
	for i, row := range art.Lines[n-2:] {
		if len(row) != 1 || row[0].Role != RoleBorder || row[0].Text != wantHint[i] {
			t.Errorf("hint row must be a single border-role span: %#v", row)
		}
	}
	for _, l := range art.PlainLines {
		if stringWidth(l) > 40 {
			t.Errorf("line exceeds max width: %q", l)
		}
	}
}

func TestFallbackOtherReasonsHaveNoHint(t *testing.T) {
	for _, reason := range []FallbackReason{FallbackUnsupported, FallbackInvalid, FallbackOversize} {
		art := fallback("gantt\n a", 40, reason)
		if len(art.PlainLines) != 4 {
			t.Errorf("reason %d: plain lines = %q", reason, art.PlainLines)
		}
		if art.FallbackReason != reason {
			t.Errorf("reason %d not preserved: %+v", reason, art)
		}
	}
}

// Exact golden frame, unbounded width: title, right-padded body, borders.
func TestFallbackExactFrame(t *testing.T) {
	art := fallback("gantt\n a", 0, FallbackUnsupported)
	want := []string{
		"╭ mermaid: gantt ──╮",
		"│ gantt" + strings.Repeat(" ", 12) + "│",
		"│  a" + strings.Repeat(" ", 15) + "│",
		"╰" + strings.Repeat("─", 18) + "╯",
	}
	if !reflect.DeepEqual(art.PlainLines, want) {
		t.Fatalf("plain = %q, want %q", art.PlainLines, want)
	}
	wantTop := Line{
		{Text: "╭", Role: RoleBorder},
		{Text: " mermaid: gantt ", Role: RoleTitle},
		{Text: "──╮", Role: RoleBorder},
	}
	if !reflect.DeepEqual(art.Lines[0], wantTop) {
		t.Errorf("top spans = %#v, want %#v", art.Lines[0], wantTop)
	}
	wantBody := Line{
		{Text: "│ ", Role: RoleBorder},
		{Text: "gantt", Role: RoleNodeText},
		{Text: strings.Repeat(" ", 11) + " │", Role: RoleBorder},
	}
	if !reflect.DeepEqual(art.Lines[1], wantBody) {
		t.Errorf("body spans = %#v, want %#v", art.Lines[1], wantBody)
	}
	wantBottom := Line{{Text: "╰" + strings.Repeat("─", 18) + "╯", Role: RoleBorder}}
	if !reflect.DeepEqual(art.Lines[3], wantBottom) {
		t.Errorf("bottom spans = %#v, want %#v", art.Lines[3], wantBottom)
	}
}

// Leading blank lines drop; interior blanks stay; trailing newline adds nothing.
func TestFallbackBodyLineSelection(t *testing.T) {
	base := fallback("gantt\n a", 0, FallbackUnsupported)
	leading := fallback("\n  \n\ngantt\n a", 0, FallbackUnsupported)
	if !reflect.DeepEqual(leading.PlainLines, base.PlainLines) {
		t.Errorf("leading blank lines must drop:\n%q\n%q", leading.PlainLines, base.PlainLines)
	}
	trailingNL := fallback("gantt\n a\n", 0, FallbackUnsupported)
	if !reflect.DeepEqual(trailingNL.PlainLines, base.PlainLines) {
		t.Errorf("trailing newline must add nothing:\n%q\n%q", trailingNL.PlainLines, base.PlainLines)
	}
	crlf := fallback("gantt\r\n a\r\n", 0, FallbackUnsupported)
	if !reflect.DeepEqual(crlf.PlainLines, base.PlainLines) {
		t.Errorf("CRLF input must match LF input:\n%q\n%q", crlf.PlainLines, base.PlainLines)
	}
	interior := fallback("gantt\n\n a", 0, FallbackUnsupported)
	if len(interior.PlainLines) != 5 {
		t.Errorf("interior blank line must render a padded row: %q", interior.PlainLines)
	}
}
