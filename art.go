// ABOUTME: Public API: Role/Span/Line/Art types, Options, and the Render entry
// ABOUTME: point that dispatches parsers and falls back to framed raw source.
// Ports the API of crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

// Package mermaidtext renders a subset of Mermaid diagram source as
// deterministic Unicode box-drawing art for terminal applications.
package mermaidtext

import (
	"strings"
	"unicode/utf8"
)

// Role identifies the semantic class of a span; callers map roles to their
// own styling. Roles mirror the upstream per-cell classes (mermaid.rs:1388)
// plus the fallback frame title (mermaid.rs:3513).
type Role uint8

const (
	RolePlain Role = iota
	RoleBorder
	RoleNodeText
	RoleEdge
	RoleEdgeLabel
	RoleTitle
)

// Span is a run of characters sharing one role.
type Span struct {
	Text string
	Role Role
}

// Line is one output row as role-tagged spans.
type Line []Span

// FallbackReason says why Render framed the raw source instead of drawing art.
type FallbackReason uint8

const (
	FallbackNone FallbackReason = iota
	FallbackUnsupported
	FallbackInvalid
	FallbackTooWide
	FallbackOversize
)

// Art is a rendered diagram. Concatenating each Lines entry's span texts
// equals the corresponding PlainLines entry. DiagramType is the recognized
// diagram family, or the source's first word when falling back.
type Art struct {
	Lines          []Line
	PlainLines     []string
	DiagramType    string
	Fallback       bool
	FallbackReason FallbackReason
}

// Options controls rendering.
type Options struct {
	// MaxWidth is the terminal display-column limit. A value <= 0 is unbounded.
	MaxWidth int
}

// Render returns ok=false only for blank input. Every nonblank input returns
// visible art, including a raw-source fallback for unsupported or invalid
// input (mermaid.rs:61).
func Render(source string, options Options) (Art, bool) {
	if strings.TrimSpace(source) == "" {
		return Art{}, false
	}
	// Upstream operates on Rust &str, which is valid UTF-8 by construction;
	// Go strings are not. Invalid byte sequences are replaced with U+FFFD so
	// output is always valid UTF-8 (see PORTING.md); valid sources pass
	// through byte-exact.
	if !utf8.ValidString(source) {
		source = strings.ToValidUTF8(source, "�")
	}
	maxWidth := max(options.MaxWidth, 0)
	for _, parse := range diagramParsers {
		art, reason, matched := parse(source, maxWidth)
		if !matched {
			continue
		}
		if reason == FallbackNone {
			return art, true
		}
		return fallback(source, maxWidth, reason), true
	}
	return fallback(source, maxWidth, FallbackUnsupported), true
}

// diagramParsers is the dispatch chain in upstream order (mermaid.rs:70-85):
// graph/flowchart, stateDiagram, classDiagram, erDiagram, sequenceDiagram.
// A parser reports matched=false when the source is not its diagram family,
// letting the next parser try. A matched parser returns rendered art with
// FallbackNone, or a reason (FallbackInvalid, FallbackTooWide,
// FallbackOversize) that sends the source to the framed fallback. No family
// parser is implemented yet, so every entry declines and all nonblank input
// renders as fallback.
var diagramParsers = []func(src string, maxWidth int) (Art, FallbackReason, bool){
	renderFlowchart,
	renderState,
	renderClassDiagram,
	renderERDiagram,
	renderSequence,
}

func renderFlowchart(src string, maxWidth int) (Art, FallbackReason, bool) {
	return Art{}, FallbackNone, false
}

func renderState(src string, maxWidth int) (Art, FallbackReason, bool) {
	return Art{}, FallbackNone, false
}

func renderClassDiagram(src string, maxWidth int) (Art, FallbackReason, bool) {
	return Art{}, FallbackNone, false
}

func renderERDiagram(src string, maxWidth int) (Art, FallbackReason, bool) {
	return Art{}, FallbackNone, false
}

func renderSequence(src string, maxWidth int) (Art, FallbackReason, bool) {
	return Art{}, FallbackNone, false
}
