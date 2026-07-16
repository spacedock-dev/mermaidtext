// ABOUTME: Tests for the sequence-diagram parser: operator table, participants,
// ABOUTME: messages, notes, autonumber, block dividers, no-ops, and caps.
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

func parseSeq(t *testing.T, src string) *sequence {
	t.Helper()
	seq, ok := parseSequence(src)
	if !ok {
		t.Fatalf("parseSequence failed for %q", src)
	}
	return seq
}

func parseSeqFails(t *testing.T, src string) {
	t.Helper()
	if _, ok := parseSequence(src); ok {
		t.Fatalf("parseSequence unexpectedly succeeded for %q", src)
	}
}

// seqMessages filters a sequence's items down to messages.
func seqMessages(seq *sequence) []seqItem {
	var out []seqItem
	for _, it := range seq.items {
		if it.kind == seqItemMessage {
			out = append(out, it)
		}
	}
	return out
}

// The operator table must match upstream exactly: same strings, same order,
// same dotted flags, same head mapping (mermaid.rs:3007). Matching order is
// table order at each scan position, so longer operators shadow prefixes.
func TestSeqOpsTableMatchesUpstream(t *testing.T) {
	want := []seqOp{
		{"-->>", true, seqHeadArrow},
		{"->>", false, seqHeadArrow},
		{"--x", true, seqHeadCross},
		{"-x", false, seqHeadCross},
		{"--)", true, seqHeadArrow},
		{"-)", false, seqHeadArrow},
		{"-->", true, seqHeadArrow},
		{"->", false, seqHeadArrow},
	}
	if !reflect.DeepEqual(seqOps, want) {
		t.Errorf("seqOps = %v, want %v", seqOps, want)
	}
}

// Ports the parse_sequence part of direct_push_sinks_decode_entities
// (mermaid.rs:3805): message text, note text, and divider text all decode
// HTML entities; quotes are required so the entity's ';' survives statement
// splitting, and the quotes themselves are kept.
func TestParseSequenceEntitySinks(t *testing.T) {
	seq := parseSeq(t,
		"sequenceDiagram\n  A->>B: \"call &lt;svc&gt;\"\n  Note over A,B: \"memo &lt;o&gt;\"\n  alt \"c &lt;x&gt;\"\n    A->>B: ok\n  end")
	found := map[seqItemKind]bool{}
	for _, it := range seq.items {
		switch {
		case it.kind == seqItemMessage && strings.Contains(it.text, "call <svc>") && !strings.Contains(it.text, "&lt;"):
			found[seqItemMessage] = true
		case it.kind == seqItemNote && strings.Contains(it.text, "memo <o>") && !strings.Contains(it.text, "&lt;"):
			found[seqItemNote] = true
		case it.kind == seqItemDivider && strings.Contains(it.text, "c <x>") && !strings.Contains(it.text, "&lt;"):
			found[seqItemDivider] = true
		}
	}
	if !found[seqItemMessage] || !found[seqItemNote] || !found[seqItemDivider] {
		t.Errorf("decoded sinks missing: message=%v note=%v divider=%v items=%+v",
			found[seqItemMessage], found[seqItemNote], found[seqItemDivider], seq.items)
	}
}

func TestParseSequenceRejectsNonSequenceHeaders(t *testing.T) {
	for _, src := range []string{
		"graph TD\n A --> B",
		"gantt\n title Plan",
		"sequence Diagram\n A->>B: x",
		"sequenceDiagram: extra\n A->>B: x",
		"",
		"   \n  ",
	} {
		parseSeqFails(t, src)
	}
}

// The header token is ASCII-case-insensitive; anything after it in the header
// statement is ignored; comments and semicolon splitting apply before the
// header is found (mermaid.rs:3075).
func TestParseSequenceHeaderVariants(t *testing.T) {
	for _, src := range []string{
		"SequenceDiagram\n A->>B: x",
		"SEQUENCEDIAGRAM\n A->>B: x",
		"sequenceDiagram trailing tokens ignored\n A->>B: x",
		"%% leading comment\nsequenceDiagram\n A->>B: x",
		"sequenceDiagram; A->>B: x",
	} {
		seq := parseSeq(t, src)
		if len(seq.labels) != 2 || len(seq.items) != 1 {
			t.Errorf("%q: labels=%v items=%d", src, seq.labels, len(seq.items))
		}
	}
}

func TestParseSequenceParticipants(t *testing.T) {
	// Declaration order wins over message order (mermaid.rs:3054).
	seq := parseSeq(t, "sequenceDiagram\n participant B\n participant A\n A->>B: hi")
	if !reflect.DeepEqual(seq.labels, []string{"B", "A"}) {
		t.Errorf("labels = %v, want [B A]", seq.labels)
	}
	msg := seqMessages(seq)[0]
	if msg.from != 1 || msg.to != 0 {
		t.Errorf("message from=%d to=%d, want 1 0", msg.from, msg.to)
	}

	// " as " aliases set display labels; the actor keyword works the same.
	seq = parseSeq(t, "sequenceDiagram\n participant C as Client\n actor S as Server\n C->>S: GET /")
	if !reflect.DeepEqual(seq.labels, []string{"Client", "Server"}) {
		t.Errorf("labels = %v, want [Client Server]", seq.labels)
	}

	// A later alias re-labels an already-registered participant.
	seq = parseSeq(t, "sequenceDiagram\n C->>D: x\n participant C as Client")
	if !reflect.DeepEqual(seq.labels, []string{"Client", "D"}) {
		t.Errorf("labels = %v, want [Client D]", seq.labels)
	}

	// Alias labels go through cleanLabel: quotes stripped, entities decoded;
	// the split is on the first " as ", so a quoted label may contain it.
	seq = parseSeq(t, "sequenceDiagram\n participant X as \"safe &lt;label&gt;\"\n X->>X: m")
	if seq.labels[0] != "safe <label>" {
		t.Errorf("labels[0] = %q, want %q", seq.labels[0], "safe <label>")
	}
	seq = parseSeq(t, "sequenceDiagram\n participant Y as b as c\n Y->>Y: m")
	if seq.labels[0] != "b as c" {
		t.Errorf("labels[0] = %q, want %q", seq.labels[0], "b as c")
	}

	// A bare participant/actor keyword is a hard parse failure.
	parseSeqFails(t, "sequenceDiagram\n participant")
	parseSeqFails(t, "sequenceDiagram\n actor")
}

func TestParseSeqMessageOps(t *testing.T) {
	cases := []struct {
		stmt   string
		dashed bool
		head   seqHead
	}{
		{"A-->>B: x", true, seqHeadArrow},
		{"A->>B: x", false, seqHeadArrow},
		{"A--xB: x", true, seqHeadCross},
		{"A-xB: x", false, seqHeadCross},
		{"A--)B: x", true, seqHeadArrow},
		{"A-)B: x", false, seqHeadArrow},
		{"A-->B: x", true, seqHeadArrow},
		{"A->B: x", false, seqHeadArrow},
	}
	for _, tc := range cases {
		seq := parseSeq(t, "sequenceDiagram\n "+tc.stmt)
		msg := seqMessages(seq)[0]
		if msg.dashed != tc.dashed || msg.head != tc.head {
			t.Errorf("%q: dashed=%v head=%v, want dashed=%v head=%v",
				tc.stmt, msg.dashed, msg.head, tc.dashed, tc.head)
		}
		if seq.labels[msg.from] != "A" || seq.labels[msg.to] != "B" {
			t.Errorf("%q: from=%q to=%q", tc.stmt, seq.labels[msg.from], seq.labels[msg.to])
		}
		if msg.text != "x" {
			t.Errorf("%q: text=%q", tc.stmt, msg.text)
		}
	}

	// The first position with any match wins: a '-' that starts no operator
	// stays part of the from-id.
	seq := parseSeq(t, "sequenceDiagram\n A-B->C: t")
	msg := seqMessages(seq)[0]
	if seq.labels[msg.from] != "A-B" || seq.labels[msg.to] != "C" {
		t.Errorf("from=%q to=%q, want A-B C", seq.labels[msg.from], seq.labels[msg.to])
	}

	// Known upstream quirk: bidirectional <<->> is unsupported; "->>" matches
	// first and the "<<" folds into the from-id (mermaid.rs:3007 note).
	seq = parseSeq(t, "sequenceDiagram\n A<<->>B: x")
	msg = seqMessages(seq)[0]
	if seq.labels[msg.from] != "A<<" || seq.labels[msg.to] != "B" {
		t.Errorf("from=%q to=%q, want A<< B", seq.labels[msg.from], seq.labels[msg.to])
	}
}

func TestParseSeqMessageActivationAndText(t *testing.T) {
	// Leading +/- activation shorthand after the operator is stripped, even
	// repeated or mixed (mermaid.rs:3229).
	for _, tc := range []struct{ stmt, to string }{
		{"A->>+B: call", "B"},
		{"B-->>-A: return", "A"},
		{"A->>+-+B: x", "B"},
		{"A->> +B: x", "B"},
	} {
		seq := parseSeq(t, "sequenceDiagram\n "+tc.stmt)
		msg := seqMessages(seq)[0]
		if seq.labels[msg.to] != tc.to {
			t.Errorf("%q: to=%q, want %q", tc.stmt, seq.labels[msg.to], tc.to)
		}
	}

	// Text handling: no colon or blank text means no text; only the first
	// colon splits; quotes are kept (message text is not cleanLabel'd).
	for _, tc := range []struct{ stmt, text string }{
		{"A->>B", ""},
		{"A->>B:", ""},
		{"A->>B:   ", ""},
		{"A->>B: hi:there", "hi:there"},
		{"A->>B: \"q &lt;r&gt;\"", "\"q <r>\""},
	} {
		seq := parseSeq(t, "sequenceDiagram\n "+tc.stmt)
		msg := seqMessages(seq)[0]
		if msg.text != tc.text {
			t.Errorf("%q: text=%q, want %q", tc.stmt, msg.text, tc.text)
		}
	}

	// Empty from- or to-ids are hard failures (mermaid.rs:3225,3236).
	parseSeqFails(t, "sequenceDiagram\n ->>B: orphan")
	parseSeqFails(t, "sequenceDiagram\n A->>: nobody")
	parseSeqFails(t, "sequenceDiagram\n A->>+: nobody")
}

func TestParseSequenceSelfMessage(t *testing.T) {
	seq := parseSeq(t, "sequenceDiagram\n A->>A: think")
	msg := seqMessages(seq)[0]
	if msg.from != msg.to || msg.from != 0 || len(seq.labels) != 1 {
		t.Errorf("self message from=%d to=%d labels=%v", msg.from, msg.to, seq.labels)
	}
}

func TestParseNoteAnchors(t *testing.T) {
	// Over with two ids normalizes to a <= b regardless of mention order.
	seq := parseSeq(t, "sequenceDiagram\n A->>B: x\n Note over B,A: t")
	note := seq.items[1]
	if note.kind != seqItemNote || note.anchor.kind != anchorOver || note.anchor.a != 0 || note.anchor.b != 1 {
		t.Errorf("anchor = %+v, want Over(0,1)", note.anchor)
	}
	if note.text != "t" {
		t.Errorf("text = %q", note.text)
	}

	// Over with one id spans that participant only.
	seq = parseSeq(t, "sequenceDiagram\n A->>B: x\n Note over A: t")
	note = seq.items[1]
	if note.anchor.kind != anchorOver || note.anchor.a != 0 || note.anchor.b != 0 {
		t.Errorf("anchor = %+v, want Over(0,0)", note.anchor)
	}

	// Left of / right of; keyword matching is ASCII-case-insensitive while id
	// case is preserved.
	seq = parseSeq(t, "sequenceDiagram\n A->>B: x\n note left of B: t\n NOTE RIGHT OF A: u")
	if l := seq.items[1]; l.anchor.kind != anchorLeft || l.anchor.a != 1 {
		t.Errorf("anchor = %+v, want Left(1)", l.anchor)
	}
	if r := seq.items[2]; r.anchor.kind != anchorRight || r.anchor.a != 0 {
		t.Errorf("anchor = %+v, want Right(0)", r.anchor)
	}

	// Notes auto-register unseen participants in mention order.
	seq = parseSeq(t, "sequenceDiagram\n Note over Z: hey\n A->>B: x")
	if !reflect.DeepEqual(seq.labels, []string{"Z", "A", "B"}) {
		t.Errorf("labels = %v, want [Z A B]", seq.labels)
	}

	// A third comma id is ignored and never registered (mermaid.rs:3196).
	seq = parseSeq(t, "sequenceDiagram\n Note over A,B,C: t")
	if _, ok := seq.index["C"]; ok || len(seq.labels) != 2 {
		t.Errorf("third id registered: labels=%v", seq.labels)
	}

	// Note text may be empty; the note is kept.
	seq = parseSeq(t, "sequenceDiagram\n Note over A: ")
	if note = seq.items[0]; note.kind != seqItemNote || note.text != "" {
		t.Errorf("empty-text note = %+v", note)
	}

	// Missing colon or unknown anchor keyword fails the whole parse.
	parseSeqFails(t, "sequenceDiagram\n A->>B: x\n Note over A")
	parseSeqFails(t, "sequenceDiagram\n A->>B: x\n Note beside A: t")
}

func TestParseSequenceAutonumber(t *testing.T) {
	seq := parseSeq(t, "sequenceDiagram\n autonumber\n A->>B: one\n B->>A: two")
	msgs := seqMessages(seq)
	if msgs[0].text != "1. one" || msgs[1].text != "2. two" {
		t.Errorf("texts = %q, %q", msgs[0].text, msgs[1].text)
	}

	// A message without text gets just "N." — no trailing space.
	seq = parseSeq(t, "sequenceDiagram\n autonumber\n A->>B")
	if got := seqMessages(seq)[0].text; got != "1." {
		t.Errorf("text = %q, want %q", got, "1.")
	}

	// Upstream ignores the token after autonumber, so "autonumber off" still
	// enables numbering (mermaid.rs:3107).
	seq = parseSeq(t, "sequenceDiagram\n autonumber off\n A->>B: x")
	if got := seqMessages(seq)[0].text; got != "1. x" {
		t.Errorf("text = %q, want %q", got, "1. x")
	}

	// Notes and dividers are not numbered and do not advance the counter.
	seq = parseSeq(t, "sequenceDiagram\n autonumber\n A->>B: a\n Note over A: n\n loop l\n A->>B: b\n end")
	msgs = seqMessages(seq)
	if msgs[0].text != "1. a" || msgs[1].text != "2. b" {
		t.Errorf("texts = %q, %q", msgs[0].text, msgs[1].text)
	}
}

func TestParseSequenceNoOpStatements(t *testing.T) {
	seq := parseSeq(t, "sequenceDiagram\n participant A\n activate A\n deactivate A\n"+
		" create participant D\n destroy A\n title T\n acctitle x\n accdescr y\n"+
		" links A: {}\n link A: url\n properties A: {}")
	if len(seq.items) != 0 {
		t.Errorf("no-op statements produced items: %+v", seq.items)
	}
	// create participant D does NOT register D (mermaid.rs:3108).
	if !reflect.DeepEqual(seq.labels, []string{"A"}) {
		t.Errorf("labels = %v, want [A]", seq.labels)
	}
}

func TestParseSequenceBlocksAndDividers(t *testing.T) {
	// Openers push a labeled block and emit a divider with the full raw
	// statement text; end pops and emits an "end" divider (mermaid.rs:3121).
	seq := parseSeq(t, "sequenceDiagram\n A->>B: m\n alt is sick\n A->>B: y\n end")
	kinds := make([]seqItemKind, len(seq.items))
	for i, it := range seq.items {
		kinds[i] = it.kind
	}
	if !reflect.DeepEqual(kinds, []seqItemKind{seqItemMessage, seqItemDivider, seqItemMessage, seqItemDivider}) {
		t.Fatalf("kinds = %v", kinds)
	}
	if seq.items[1].text != "alt is sick" || seq.items[3].text != "end" {
		t.Errorf("divider texts = %q, %q", seq.items[1].text, seq.items[3].text)
	}

	// Every opener keyword produces a divider.
	for _, kw := range []string{"loop", "alt", "opt", "par", "critical", "break"} {
		seq := parseSeq(t, "sequenceDiagram\n A->>B: m\n "+kw+" cond\n end")
		if seq.items[1].kind != seqItemDivider || seq.items[1].text != kw+" cond" {
			t.Errorf("%s: divider = %+v", kw, seq.items[1])
		}
	}

	// else/and/option are skipped without an open labeled block, including
	// inside rect/box (mermaid.rs:3122); end on an empty stack is silent.
	seq = parseSeq(t, "sequenceDiagram\n A->>B: x\n else nope\n and nope\n option nope\n end")
	if len(seq.items) != 1 {
		t.Errorf("items = %+v, want just the message", seq.items)
	}
	seq = parseSeq(t, "sequenceDiagram\n rect rgb(1,2,3)\n A->>B: x\n else inside rect\n end\n end")
	if len(seq.items) != 1 {
		t.Errorf("items = %+v, want just the message", seq.items)
	}

	// else/and/option inside a labeled block emit dividers without pushing.
	seq = parseSeq(t, "sequenceDiagram\n critical connect\n A->>B: try\n option timeout\n A->>A: log\n end")
	var dividers []string
	for _, it := range seq.items {
		if it.kind == seqItemDivider {
			dividers = append(dividers, it.text)
		}
	}
	if !reflect.DeepEqual(dividers, []string{"critical connect", "option timeout", "end"}) {
		t.Errorf("dividers = %v", dividers)
	}

	// A box's end is silent and does not close the enclosing labeled block.
	seq = parseSeq(t, "sequenceDiagram\n loop l1\n box g\n participant A\n end\n A->>B: hi\n A->>B: bye\n end")
	dividers = dividers[:0]
	for _, it := range seq.items {
		if it.kind == seqItemDivider {
			dividers = append(dividers, it.text)
		}
	}
	if !reflect.DeepEqual(dividers, []string{"loop l1", "end"}) {
		t.Errorf("dividers = %v, want [loop l1 end]", dividers)
	}
}

func TestParseSequenceCaps(t *testing.T) {
	// maxNodes participants parse; one more fails the whole parse.
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	for i := 0; i < maxNodes; i++ {
		fmt.Fprintf(&b, " participant P%d\n", i)
	}
	seq := parseSeq(t, b.String())
	if len(seq.labels) != maxNodes {
		t.Errorf("labels = %d, want %d", len(seq.labels), maxNodes)
	}
	fmt.Fprintf(&b, " participant P%d\n", maxNodes)
	parseSeqFails(t, b.String())

	// maxEdges items parse; one more fails.
	b.Reset()
	b.WriteString("sequenceDiagram\n")
	for i := 0; i < maxEdges; i++ {
		fmt.Fprintf(&b, " A->>B: m%d\n", i)
	}
	seq = parseSeq(t, b.String())
	if len(seq.items) != maxEdges {
		t.Errorf("items = %d, want %d", len(seq.items), maxEdges)
	}
	b.WriteString(" A->>B: over\n")
	parseSeqFails(t, b.String())
}

// A diagram that registers no participants fails even when it produced
// dividers (mermaid.rs:3173).
func TestParseSequenceNoParticipantsFails(t *testing.T) {
	for _, src := range []string{
		"sequenceDiagram",
		"sequenceDiagram\n autonumber",
		"sequenceDiagram\n title hey",
		"sequenceDiagram\n loop x\n end",
	} {
		parseSeqFails(t, src)
	}
}

// Unknown statements (no operator anywhere) abort the parse.
func TestParseSequenceUnknownStatementFails(t *testing.T) {
	parseSeqFails(t, "sequenceDiagram\n A->>B: hi\n garbage statement here")
}
