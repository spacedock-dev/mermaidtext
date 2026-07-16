// ABOUTME: Fuzz tests asserting Render never panics, hangs, emits invalid
// ABOUTME: UTF-8, breaks the span/plain invariant, or renders nondeterministically.

package mermaidtext

import (
	"testing"
	"unicode/utf8"
)

func FuzzRender(f *testing.F) {
	seeds := []struct {
		src   string
		width int
	}{
		{"", 0},
		{"   \n\t\n", 80},
		{"flowchart LR\n  A[Draft] --> B{Approve?}\n  B -->|yes| C[Ship]\n", 80},
		{"graph TD\n  A --> B\n  B --> A\n", 40},
		{"sequenceDiagram\n  participant A\n  A->>B: hi\n", 80},
		{"stateDiagram-v2\n  [*] --> S1\n  S1 --> [*]\n", 60},
		{"classDiagram\n  Animal <|-- Duck\n", 60},
		{"erDiagram\n  A ||--|| B : has\n", 60},
		{"pie title Unsupported\n \"x\": 1\n", 24},
		{"graph LR\n  A[\"&lt;b&gt;宽字符 &  control\"] --> B\n", 30},
		{"flowchart TB\n" + string(rune(0x1F600)) + " --> B\n", 5},
		{"graph TD\n  A --> B %% comment; C\n", -3},
	}
	for _, s := range seeds {
		f.Add(s.src, s.width)
	}
	f.Fuzz(func(t *testing.T, src string, width int) {
		// Bound pathological widths; the API treats <=0 as unbounded and the
		// contract only concerns display-column limits, not overflow games.
		if width > 1<<20 {
			width = 1 << 20
		}
		opts := Options{MaxWidth: width}
		art, ok := renderOnce(t, src, opts)
		art2, ok2 := renderOnce(t, src, opts)
		if ok != ok2 {
			t.Fatalf("nondeterministic ok: %v vs %v", ok, ok2)
		}
		if !artEqual(art, art2) {
			t.Fatal("nondeterministic art for identical input")
		}
		if !ok {
			if len(art.Lines) != 0 || len(art.PlainLines) != 0 {
				t.Fatal("ok=false must carry empty art")
			}
			return
		}
		if len(art.PlainLines) == 0 {
			t.Fatal("nonblank input must render visible art")
		}
		if len(art.Lines) != len(art.PlainLines) {
			t.Fatalf("Lines/PlainLines length mismatch: %d vs %d", len(art.Lines), len(art.PlainLines))
		}
		for i, plain := range art.PlainLines {
			if !utf8.ValidString(plain) {
				t.Fatalf("line %d is invalid UTF-8: %q", i, plain)
			}
			joined := ""
			for _, span := range art.Lines[i] {
				if !utf8.ValidString(span.Text) {
					t.Fatalf("line %d span is invalid UTF-8: %q", i, span.Text)
				}
				joined += span.Text
			}
			if joined != plain {
				t.Fatalf("line %d span concat %q != plain %q", i, joined, plain)
			}
		}
	})
}

func renderOnce(t *testing.T, src string, opts Options) (Art, bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Render panicked: %v", r)
		}
	}()
	return Render(src, opts)
}

func artEqual(a, b Art) bool {
	if a.DiagramType != b.DiagramType || a.Fallback != b.Fallback ||
		a.FallbackReason != b.FallbackReason ||
		len(a.Lines) != len(b.Lines) || len(a.PlainLines) != len(b.PlainLines) {
		return false
	}
	for i := range a.PlainLines {
		if a.PlainLines[i] != b.PlainLines[i] {
			return false
		}
	}
	for i := range a.Lines {
		if len(a.Lines[i]) != len(b.Lines[i]) {
			return false
		}
		for j := range a.Lines[i] {
			if a.Lines[i][j] != b.Lines[i][j] {
				return false
			}
		}
	}
	return true
}
