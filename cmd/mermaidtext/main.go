// ABOUTME: CLI for the mermaidtext library: reads Mermaid source from stdin
// ABOUTME: or a file and writes the rendered plain-text art to stdout.

// Command mermaidtext renders Mermaid diagram source as Unicode box-drawing
// art:
//
//	mermaidtext [-width N] [file]
//
// It reads stdin when file is absent or "-", writes plain lines to stdout
// with one trailing newline, and never colorizes. Unsupported or invalid
// Mermaid input still renders (as a framed raw-source fallback) and exits
// zero; only CLI and I/O errors exit nonzero.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spacedock-dev/mermaidtext"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mermaidtext:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("mermaidtext", flag.ContinueOnError)
	width := fs.Int("width", 0, "terminal display-column limit (<= 0 is unbounded)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("expected at most one file argument, got %d", fs.NArg())
	}

	src, err := readSource(fs.Arg(0), stdin)
	if err != nil {
		return err
	}

	art, ok := mermaidtext.Render(src, mermaidtext.Options{MaxWidth: *width})
	if !ok {
		return nil
	}
	var b strings.Builder
	for _, line := range art.PlainLines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	_, err = io.WriteString(stdout, b.String())
	return err
}

func readSource(path string, stdin io.Reader) (string, error) {
	if path == "" || path == "-" {
		b, err := io.ReadAll(stdin)
		return string(b), err
	}
	b, err := os.ReadFile(path)
	return string(b), err
}
