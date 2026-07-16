// ABOUTME: Tests for the mermaidtext CLI: stdin/file/'-' input selection,
// ABOUTME: -width flag, plain output with one trailing newline, I/O errors.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unsupported diagram source: renders as a stable framed fallback regardless
// of which diagram families the library supports.
const pieSrc = "pie title Pets and other household animal companions\n  \"Dogs\" : 42\n"

func TestRunReadsStdin(t *testing.T) {
	var out bytes.Buffer
	err := run([]string{}, strings.NewReader(pieSrc), &out)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	got := out.String()
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("output must end with exactly one trailing newline, got %q", got)
	}
	if !strings.Contains(got, "pie") {
		t.Errorf("fallback must preserve raw source, got %q", got)
	}
}

func TestRunDashReadsStdin(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"-"}, strings.NewReader(pieSrc), &out); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "pie") {
		t.Errorf("expected fallback output, got %q", out.String())
	}
}

func TestRunReadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.mmd")
	if err := os.WriteFile(path, []byte(pieSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{path}, strings.NewReader("ignored"), &out); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "pie") {
		t.Errorf("expected file content rendered, got %q", out.String())
	}
}

func TestRunMissingFileFails(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{filepath.Join(t.TempDir(), "absent.mmd")}, strings.NewReader(""), &out); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestRunWidthFlag(t *testing.T) {
	var wide, narrow bytes.Buffer
	if err := run([]string{}, strings.NewReader(pieSrc), &wide); err != nil {
		t.Fatal(err)
	}
	// Width 20 is satisfiable for this source's fallback frame; widths below
	// the frame's minimum (title width) may exceed the limit per the upstream
	// fallback contract.
	if err := run([]string{"-width", "20"}, strings.NewReader(pieSrc), &narrow); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(narrow.String(), "\n"), "\n") {
		if n := len([]rune(line)); n > 20 {
			t.Errorf("line exceeds width 20 (%d): %q", n, line)
		}
	}
	if wide.String() == narrow.String() {
		t.Error("width flag should change output for this source")
	}
}

func TestRunBlankInputSucceedsWithNoOutput(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{}, strings.NewReader("  \n \n"), &out); err != nil {
		t.Fatalf("run: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("blank input must produce no output, got %q", out.String())
	}
}

func TestRunExtraArgsFail(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"a.mmd", "b.mmd"}, strings.NewReader(""), &out); err == nil {
		t.Error("expected error for extra positional arguments")
	}
}
