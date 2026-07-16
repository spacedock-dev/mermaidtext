// ABOUTME: Tests for sequence-diagram layout and rendering: upstream Group 12
// ABOUTME: ports, exact goldens, note geometry, gap resolution, and fallbacks.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// lineRow returns the index of the first output line containing needle,
// failing the test when absent (hardening the upstream Option comparisons).
func lineRow(t *testing.T, out, needle string) int {
	t.Helper()
	for i, l := range strings.Split(out, "\n") {
		if strings.Contains(l, needle) {
			return i
		}
	}
	t.Fatalf("needle %q not found in:\n%s", needle, out)
	return -1
}

// assertGolden renders src at width 120 and compares every plain line
// verbatim; renderAt also checks the span-concat == plain invariant.
func assertGolden(t *testing.T, src string, want []string) {
	t.Helper()
	art := renderAt(t, src, 120)
	if art.Fallback {
		t.Fatalf("unexpected fallback:\n%s", strings.Join(art.PlainLines, "\n"))
	}
	if !reflect.DeepEqual(art.PlainLines, want) {
		t.Errorf("golden mismatch:\ngot:\n%s\nwant:\n%s",
			strings.Join(art.PlainLines, "\n"), strings.Join(want, "\n"))
	}
}

// Ports sequence_renders_actors_and_messages (mermaid.rs:5011).
func TestSequenceRendersActorsAndMessages(t *testing.T) {
	out := plain(t, "sequenceDiagram\n Alice->>Bob: Hello Bob\n Bob-->>Alice: Hi Alice")
	for _, needle := range []string{"Alice", "Bob", "Hello Bob", "▶", "◄", "╌"} {
		if !strings.Contains(out, needle) {
			t.Errorf("missing %q:\n%s", needle, out)
		}
	}
	if got := strings.Count(out, "│ Alice │"); got != 2 {
		t.Errorf("actor boxes repeat at bottom: count=%d\n%s", got, out)
	}
}

// Ports sequence_participant_as_label (mermaid.rs:5027).
func TestSequenceParticipantAsLabel(t *testing.T) {
	out := plain(t, "sequenceDiagram\n participant C as Client\n participant S as Server\n C->>S: GET /")
	if !strings.Contains(out, "Client") || !strings.Contains(out, "Server") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_declared_order_wins (mermaid.rs:5036); the upstream
// Option comparison is hardened to require both needles present.
func TestSequenceDeclaredOrderWins(t *testing.T) {
	out := plain(t, "sequenceDiagram\n participant B\n participant A\n A->>B: hi")
	line := strings.Split(out, "\n")[1]
	bIdx := strings.Index(line, "B")
	aIdx := strings.Index(line, "A")
	if bIdx < 0 || aIdx < 0 || bIdx >= aIdx {
		t.Errorf("B declared first sits left (B@%d A@%d):\n%s", bIdx, aIdx, out)
	}
}

// Ports sequence_self_message_loops (mermaid.rs:5046).
func TestSequenceSelfMessageLoops(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A->>A: think")
	for _, needle := range []string{"╮", "╯", "think"} {
		if !strings.Contains(out, needle) {
			t.Errorf("missing %q:\n%s", needle, out)
		}
	}
}

// Ports sequence_cross_head (mermaid.rs:5054).
func TestSequenceCrossHead(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A-x B: lost")
	if !strings.Contains(out, "×") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_note_over_renders_box (mermaid.rs:5060).
func TestSequenceNoteOverRendersBox(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A->>B: hi\n Note over A,B: happy path")
	if !strings.Contains(out, "happy path") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_autonumber_prefixes_messages (mermaid.rs:5066).
func TestSequenceAutonumberPrefixesMessages(t *testing.T) {
	out := plain(t, "sequenceDiagram\n autonumber\n A->>B: one\n B->>A: two")
	if !strings.Contains(out, "1. one") || !strings.Contains(out, "2. two") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_loop_renders_divider_and_end (mermaid.rs:5073).
func TestSequenceLoopRendersDividerAndEnd(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A->>B: hi\n loop retry x3\n A->>B: again\n end")
	if !strings.Contains(out, "loop retry x3") || !strings.Contains(out, " end ") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_rect_block_is_invisible (mermaid.rs:5080).
func TestSequenceRectBlockIsInvisible(t *testing.T) {
	out := plain(t, "sequenceDiagram\n rect rgb(0,0,0)\n A->>B: hi\n end")
	if strings.Contains(out, "rect") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, " end ") {
		t.Errorf("rect end is silent:\n%s", out)
	}
}

// Ports sequence_box_end_does_not_close_enclosing_block (mermaid.rs:5087).
func TestSequenceBoxEndDoesNotCloseEnclosingBlock(t *testing.T) {
	out := plain(t, "sequenceDiagram\n loop l1\n box g\n participant A\n end\n A->>B: hi\n A->>B: bye\n end")
	if got := strings.Count(out, " end "); got != 1 {
		t.Errorf("box end is silent, loop end renders: count=%d\n%s", got, out)
	}
	if !(lineRow(t, out, "loop l1") < lineRow(t, out, "hi") && lineRow(t, out, "bye") < lineRow(t, out, " end ")) {
		t.Errorf("messages stay inside the loop:\n%s", out)
	}
	if strings.Contains(out, "box") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_critical_option_renders_dividers (mermaid.rs:5106).
func TestSequenceCriticalOptionRendersDividers(t *testing.T) {
	out := plain(t, "sequenceDiagram\n critical connect\n A->>B: try\n option timeout\n A->>A: log\n end")
	if !strings.Contains(out, "critical connect") {
		t.Errorf("valid critical diagram renders:\n%s", out)
	}
	if !strings.Contains(out, "option timeout") || !strings.Contains(out, " end ") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_long_label_widens_gap (mermaid.rs:5119).
func TestSequenceLongLabelWidensGap(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A->>B: a very long message label that needs room\n B-->>A: ok")
	if !strings.Contains(out, "a very long message label that needs room") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_unparseable_arrow_falls_back (mermaid.rs:5188).
func TestSequenceUnparseableArrowFallsBack(t *testing.T) {
	out := plain(t, "sequenceDiagram\n ->>B: orphan")
	if !strings.Contains(out, "mermaid: sequenceDiagram") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_unknown_statement_falls_back (mermaid.rs:5194).
func TestSequenceUnknownStatementFallsBack(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A->>B: hi\n garbage statement here")
	if !strings.Contains(out, "mermaid: sequenceDiagram") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_over_wide_falls_back (mermaid.rs:5200).
func TestSequenceOverWideFallsBack(t *testing.T) {
	art := renderAt(t, "sequenceDiagram\n A->>B: this label is far wider than the available pane width", 30)
	out := strings.Join(art.PlainLines, "\n")
	if !strings.Contains(out, "mermaid: sequenceDiagram") {
		t.Errorf("%s", out)
	}
	if art.FallbackReason != FallbackTooWide {
		t.Errorf("reason = %d, want FallbackTooWide", art.FallbackReason)
	}
}

// Ports sequence_over_cap_falls_back (mermaid.rs:5213).
func TestSequenceOverCapFallsBack(t *testing.T) {
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, " A->>B: msg %d\n", i)
	}
	out := plain(t, b.String())
	if !strings.Contains(out, "mermaid: sequenceDiagram") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_activation_markers_are_stripped (mermaid.rs:5223).
func TestSequenceActivationMarkersAreStripped(t *testing.T) {
	out := plain(t, "sequenceDiagram\n A->>+B: call\n B-->>-A: return")
	if !strings.Contains(out, "call") || !strings.Contains(out, "return") {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, "+") {
		t.Errorf("%s", out)
	}
}

// Ports sequence_rows_are_rectangular_and_sentinel_free (mermaid.rs:5231).
func TestSequenceRowsAreRectangularAndSentinelFree(t *testing.T) {
	out := plain(t, "sequenceDiagram\n Alice->>Bob: hi\n Note over Alice: solo note")
	if strings.ContainsRune(out, cont) {
		t.Errorf("sentinel leaked:\n%s", out)
	}
	if !strings.Contains(out, "solo note") {
		t.Errorf("%s", out)
	}
}

// noteGeometry unit cases derived from mermaid.rs:3244 with PAD = 1.
func TestNoteGeometry(t *testing.T) {
	xs := []int{2, 9}
	cases := []struct {
		name         string
		anchor       noteAnchor
		textW        int
		wantX, wantW int
	}{
		{"over span", noteAnchor{kind: anchorOver, a: 0, b: 1}, 2, 0, 12},
		{"over solo clamps left", noteAnchor{kind: anchorOver, a: 0, b: 0}, 4, 0, 8},
		{"left of", noteAnchor{kind: anchorLeft, a: 1}, 1, 3, 5},
		{"left of clamps at zero", noteAnchor{kind: anchorLeft, a: 0}, 10, 0, 14},
		{"right of", noteAnchor{kind: anchorRight, a: 0}, 1, 4, 5},
		{"right of last", noteAnchor{kind: anchorRight, a: 1}, 3, 11, 7},
	}
	for _, tc := range cases {
		x, w := noteGeometry(xs, tc.anchor, tc.textW)
		if x != tc.wantX || w != tc.wantW {
			t.Errorf("%s: got (%d,%d), want (%d,%d)", tc.name, x, w, tc.wantX, tc.wantW)
		}
	}
}

// Exact golden for a single rightward message with text, derived by hand
// from the upstream layout rules (mermaid.rs:3259-3486).
func TestSequenceGoldenMessage(t *testing.T) {
	assertGolden(t, "sequenceDiagram\n A->>B: hi", []string{
		"┌───┐  ┌───┐",
		"│ A │  │ B │",
		"└─┬─┘  └─┬─┘",
		"  │      │",
		"  │  hi  │",
		"  ├─────▶│",
		"  │      │",
		"┌─┴─┐  ┌─┴─┐",
		"│ A │  │ B │",
		"└───┘  └───┘",
	})
}

// Exact golden for a self-message loop (mermaid.rs:3427-3444).
func TestSequenceGoldenSelfMessage(t *testing.T) {
	assertGolden(t, "sequenceDiagram\n A->>A: think", []string{
		"┌───┐",
		"│ A │",
		"└─┬─┘",
		"  │",
		"  ├──╮",
		"  │  │ think",
		"  │◄─╯",
		"  │",
		"┌─┴─┐",
		"│ A │",
		"└───┘",
	})
}

// Exact golden for block dividers: full-width rules that sever the
// lifelines, labeled from column 2 with single-space padding
// (mermaid.rs:3470-3476).
func TestSequenceGoldenDividers(t *testing.T) {
	assertGolden(t, "sequenceDiagram\n A->>B: hi\n loop go\n A->>B: yo\n end", []string{
		"┌───┐  ┌───┐",
		"│ A │  │ B │",
		"└─┬─┘  └─┬─┘",
		"  │      │",
		"  │  hi  │",
		"  ├─────▶│",
		"  │      │",
		"── loop go ──",
		"  │      │",
		"  │  yo  │",
		"  ├─────▶│",
		"  │      │",
		"── end ──────",
		"  │      │",
		"┌─┴─┐  ┌─┴─┐",
		"│ A │  │ B │",
		"└───┘  └───┘",
	})
}

// Exact golden for a solo note: the note box is drawn before the lifelines,
// so the covered lifeline cells are skipped and the lifeline visually passes
// behind the note (mermaid.rs:3396-3415).
func TestSequenceGoldenNoteOver(t *testing.T) {
	assertGolden(t, "sequenceDiagram\n Alice->>Bob: hi\n Note over Alice: solo note", []string{
		"┌───────┐  ┌─────┐",
		"│ Alice │  │ Bob │",
		"└───┬───┘  └──┬──┘",
		"    │         │",
		"    │   hi    │",
		"    ├────────▶│",
		"    │         │",
		"┌───────────┐ │",
		"│ solo note │ │",
		"└───────────┘ │",
		"    │         │",
		"┌───┴───┐  ┌──┴──┐",
		"│ Alice │  │ Bob │",
		"└───────┘  └─────┘",
	})
}

// A participant with no items still renders both box rows and a stub
// lifeline; the all-blank row between them must keep the span/plain
// invariant (empty styled line for an empty plain line).
func TestSequenceGoldenParticipantsOnly(t *testing.T) {
	assertGolden(t, "sequenceDiagram\n participant A", []string{
		"┌───┐",
		"│ A │",
		"└─┬─┘",
		"",
		"┌─┴─┐",
		"│ A │",
		"└───┘",
	})
}

// Gap resolution must process equal-span requirements in item order
// (upstream sort_by_key is stable, mermaid.rs:3315). With A->>C before
// B->>D, the A->>C deficit lands in gaps[1] first, which the B->>D span
// then reuses: max line width is exactly 39. An unstable order would grow
// gaps[2] first and widen the canvas to 47.
func TestSequenceGapResolutionStableOrder(t *testing.T) {
	src := "sequenceDiagram\n participant A\n participant B\n participant C\n participant D\n" +
		" A->>C: " + strings.Repeat("m", 20) + "\n B->>D: " + strings.Repeat("n", 25)
	art := renderAt(t, src, 120)
	if art.Fallback {
		t.Fatalf("unexpected fallback:\n%s", strings.Join(art.PlainLines, "\n"))
	}
	out := strings.Join(art.PlainLines, "\n")
	if !strings.Contains(out, strings.Repeat("m", 20)) || !strings.Contains(out, strings.Repeat("n", 25)) {
		t.Errorf("labels truncated:\n%s", out)
	}
	if strings.Contains(out, "…") {
		t.Errorf("unexpected ellipsis:\n%s", out)
	}
	maxW := 0
	for _, l := range art.PlainLines {
		maxW = max(maxW, stringWidth(l))
	}
	if maxW != 39 {
		t.Errorf("max line width = %d, want 39 (stable gap resolution)\n%s", maxW, out)
	}
	again := renderAt(t, src, 120)
	if !reflect.DeepEqual(art.PlainLines, again.PlainLines) {
		t.Errorf("output not deterministic")
	}
}

// Wide-glyph participant labels keep the box aligned and leak no sentinel.
func TestSequenceWideGlyphLabel(t *testing.T) {
	art := renderAt(t, "sequenceDiagram\n participant J as 日本語\n J->>J: ok", 120)
	if art.Fallback {
		t.Fatalf("unexpected fallback:\n%s", strings.Join(art.PlainLines, "\n"))
	}
	out := strings.Join(art.PlainLines, "\n")
	if strings.ContainsRune(out, cont) {
		t.Errorf("sentinel leaked:\n%s", out)
	}
	if !strings.Contains(out, "日本語") {
		t.Errorf("%s", out)
	}
	for i := 0; i < 3; i++ {
		if w := stringWidth(art.PlainLines[i]); w != 10 {
			t.Errorf("box row %d width = %d, want 10: %q", i, w, art.PlainLines[i])
		}
	}
}

// Render metadata: a drawn sequence diagram reports its family; the three
// fallback flavors report distinct reasons (parse failure declines and, as
// the last parser, surfaces FallbackUnsupported; width and cell overflows
// are detected after a successful parse).
func TestSequenceRenderMetadata(t *testing.T) {
	art := renderAt(t, "sequenceDiagram\n A->>B: hi", 120)
	if art.Fallback || art.FallbackReason != FallbackNone || art.DiagramType != "sequenceDiagram" {
		t.Errorf("art metadata = %+v", art)
	}

	art = renderAt(t, "sequenceDiagram\n garbage statement here", 120)
	if !art.Fallback || art.FallbackReason != FallbackUnsupported {
		t.Errorf("parse failure: fallback=%v reason=%d", art.Fallback, art.FallbackReason)
	}

	art = renderAt(t, "sequenceDiagram\n A->>B: "+strings.Repeat("x", 300000), 0)
	if !art.Fallback || art.FallbackReason != FallbackOversize {
		t.Errorf("cell overflow: fallback=%v reason=%d", art.Fallback, art.FallbackReason)
	}
	if strings.Contains(strings.Join(art.PlainLines, "\n"), "open the image") {
		t.Errorf("oversize fallback must not carry the too-wide hint")
	}
}
