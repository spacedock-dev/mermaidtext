// ABOUTME: Named safety caps and layout constants shared by every rendering phase.
// ABOUTME: Values are pinned to the upstream constants; changing any of them breaks output parity.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

const (
	// maxLabel caps edge/self-loop label display columns (mermaid.rs:29).
	maxLabel = 28
	// pad is the horizontal padding inside node/note boxes (mermaid.rs:30).
	pad = 1
	// gapX separates sibling nodes horizontally (mermaid.rs:31).
	gapX = 3
	// gapY is the minimum vertical gap between ranks (mermaid.rs:32).
	gapY = 2
	// wrapWidth caps node-label display columns per line (mermaid.rs:35).
	wrapWidth = 24
	// maxLines caps wrapped label lines; overflow truncates with an ellipsis (mermaid.rs:36).
	maxLines = 4
	// maxNodes caps nodes and sequence participants; exceeding fails the parse (mermaid.rs:44).
	maxNodes = 128
	// maxEdges caps edges and sequence items; exceeding fails the parse (mermaid.rs:45).
	maxEdges = 512
	// maxGroups caps subgraphs (mermaid.rs:46).
	maxGroups = 24
	// maxGroupDepth caps subgraph nesting depth (mermaid.rs:47).
	maxGroupDepth = 6
	// maxCanvasCells caps w*h canvas cells; exceeding renders the fallback (mermaid.rs:48).
	maxCanvasCells = 1 << 21
	// entityLookahead bounds how far past '&' the ';' of an HTML entity may sit (mermaid.rs:494).
	entityLookahead = 10
	// maxMembers caps class members per list and ER attributes; the 9th entry
	// becomes an ellipsis and later ones are dropped (mermaid.rs:926).
	maxMembers = 8
	// seqGap is the minimum horizontal gap between adjacent sequence lifelines (mermaid.rs:3006).
	seqGap = 5
)

// labelBreakChars are identifier-boundary characters preferred as break points
// when a single word is too wide to fit, so it is not sliced mid-segment
// (mermaid.rs:41). All are single-byte ASCII.
const labelBreakChars = "_-./"

// cont marks the trailing column of a wide glyph; never emitted (mermaid.rs:43).
const cont = '\x00'

// tooWideHint is appended below the fallback frame when layout exceeded the
// width cap (mermaid.rs:3503). The dash is U+2014 EM DASH.
const tooWideHint = "This diagram is too wide to display here — open the image to view it in full."
