// ABOUTME: Cell-grid canvas: char/class/mask/style/occupied planes, segment and
// ABOUTME: junction drawing, mask finalization to box glyphs, flips, and span output.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"strings"
	"unicode"
)

// Direction bits OR-ed into canvas masks and decoded by maskChar (mermaid.rs:1383).
const (
	bitU uint8 = 1
	bitD uint8 = 2
	bitL uint8 = 4
	bitR uint8 = 8
)

// cls classifies a cell for styling; runs of equal classes become spans
// (mermaid.rs:1388).
type cls uint8

const (
	clsEmpty cls = iota
	clsBorder
	clsText
	clsEdge
	clsEdgeLabel
)

// Per-cell line-style bits (mermaid.rs:1397). finalizeMask matches the
// accumulated byte exactly: only pure styDot renders dotted and only pure
// styThick renders thick; any mix falls through to the plain glyph.
const (
	styDot   uint8 = 1
	styThick uint8 = 2
	stySolid uint8 = 4
)

// canvas is a w×h cell grid with parallel planes (mermaid.rs:1401).
type canvas struct {
	w, h     int
	ch       []rune
	cls      []cls
	mask     []uint8
	style    []uint8
	occupied []bool
	curStyle uint8
}

func newCanvas(w, h int) *canvas {
	n := w * h
	c := &canvas{
		w:        w,
		h:        h,
		ch:       make([]rune, n),
		cls:      make([]cls, n),
		mask:     make([]uint8, n),
		style:    make([]uint8, n),
		occupied: make([]bool, n),
		curStyle: stySolid,
	}
	for i := range c.ch {
		c.ch[i] = ' '
	}
	return c
}

func (c *canvas) idx(x, y int) int {
	return y*c.w + x
}

func (c *canvas) inBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.w && y < c.h
}

// set writes a char and class; mask, style, and occupied are untouched
// (mermaid.rs:1431).
func (c *canvas) set(x, y int, ch rune, cl cls) {
	if !c.inBounds(x, y) {
		return
	}
	i := c.idx(x, y)
	c.ch[i] = ch
	c.cls[i] = cl
}

// addBits ORs direction bits and the current line style into a cell unless it
// is occupied; the cell reclasses to Edge unless it is Border (mermaid.rs:1440).
func (c *canvas) addBits(x, y int, bits uint8) {
	if !c.inBounds(x, y) {
		return
	}
	i := c.idx(x, y)
	if c.occupied[i] {
		return
	}
	c.mask[i] |= bits
	c.style[i] |= c.curStyle
	if c.cls[i] != clsBorder {
		c.cls[i] = clsEdge
	}
}

// blit copies ch/cls/style from sub at offset (ox, oy) and marks every
// destination cell occupied; masks are not copied because sub-canvases arrive
// already finalized (mermaid.rs:1455).
func (c *canvas) blit(sub *canvas, ox, oy int) {
	for sy := 0; sy < sub.h; sy++ {
		for sx := 0; sx < sub.w; sx++ {
			x, y := ox+sx, oy+sy
			if !c.inBounds(x, y) {
				continue
			}
			si := sub.idx(sx, sy)
			di := c.idx(x, y)
			c.ch[di] = sub.ch[si]
			c.cls[di] = sub.cls[si]
			c.style[di] = sub.style[si]
			c.occupied[di] = true
		}
	}
}

// junction ORs direction bits ignoring occupancy and without touching style,
// punching edge connections through box borders (mermaid.rs:1472).
func (c *canvas) junction(x, y int, bits uint8) {
	if !c.inBounds(x, y) {
		return
	}
	i := c.idx(x, y)
	c.mask[i] |= bits
	if c.cls[i] != clsBorder {
		c.cls[i] = clsEdge
	}
}

// segV draws a vertical segment; endpoints get only the inward bit
// (mermaid.rs:1483).
func (c *canvas) segV(x, y0, y1 int) {
	a, b := min(y0, y1), max(y0, y1)
	for y := a; y <= b; y++ {
		var bits uint8
		if y > a {
			bits |= bitU
		}
		if y < b {
			bits |= bitD
		}
		c.addBits(x, y, bits)
	}
}

// segH draws a horizontal segment (mermaid.rs:1497).
func (c *canvas) segH(y, x0, x1 int) {
	a, b := min(x0, x1), max(x0, x1)
	for x := a; x <= b; x++ {
		var bits uint8
		if x > a {
			bits |= bitL
		}
		if x < b {
			bits |= bitR
		}
		c.addBits(x, y, bits)
	}
}

// finalizeMask converts mask bits on still-blank cells into box-drawing
// glyphs; explicitly set chars win over the mask (mermaid.rs:1511).
func (c *canvas) finalizeMask() {
	for i := range c.ch {
		if c.mask[i] != 0 && c.ch[i] == ' ' {
			g := maskChar(c.mask[i])
			switch c.style[i] {
			case styDot:
				g = dottedChar(g)
			case styThick:
				g = thickChar(g)
			}
			c.ch[i] = g
		}
	}
}

// flipVertical mirrors top-to-bottom for BT (rows reorder; within-row text is
// unaffected, so labels stay readable). Box-drawing glyphs flip too
// (mermaid.rs:1526).
func (c *canvas) flipVertical() {
	for y := 0; y < c.h/2; y++ {
		y2 := c.h - 1 - y
		for x := 0; x < c.w; x++ {
			i, j := c.idx(x, y), c.idx(x, y2)
			c.ch[i], c.ch[j] = c.ch[j], c.ch[i]
			c.cls[i], c.cls[j] = c.cls[j], c.cls[i]
		}
	}
	for i, ch := range c.ch {
		c.ch[i] = flipGlyphV(ch)
	}
}

// flipHorizontal mirrors left-to-right for RL. Mirroring reverses each row,
// so after flipping glyphs each text/label run is reversed back to reading
// order; runs are keyed by the exact class value (mermaid.rs:1542).
func (c *canvas) flipHorizontal() {
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w/2; x++ {
			x2 := c.w - 1 - x
			i, j := c.idx(x, y), c.idx(x2, y)
			c.ch[i], c.ch[j] = c.ch[j], c.ch[i]
			c.cls[i], c.cls[j] = c.cls[j], c.cls[i]
		}
	}
	for i, ch := range c.ch {
		c.ch[i] = flipGlyphH(ch)
	}
	for y := 0; y < c.h; y++ {
		x := 0
		for x < c.w {
			cl := c.cls[c.idx(x, y)]
			if cl == clsText || cl == clsEdgeLabel {
				start := c.idx(x, y)
				for x < c.w && c.cls[c.idx(x, y)] == cl {
					x++
				}
				end := c.idx(x, y)
				reverseRunes(c.ch[start:end])
			} else {
				x++
			}
		}
	}
}

func reverseRunes(rs []rune) {
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
}

// toLines converts the grid to role-tagged spans and right-trimmed plain rows
// (mermaid.rs:1572). CONT cells are skipped entirely; span runs are keyed by
// class only; a fully blank row keeps a full-width styled line while its plain
// line trims to "".
func (c *canvas) toLines() ([]Line, []string) {
	styled := make([]Line, 0, c.h)
	plain := make([]string, 0, c.h)
	for y := 0; y < c.h; y++ {
		last := c.w
		for x := c.w - 1; x >= 0; x-- {
			ch := c.ch[c.idx(x, y)]
			if ch != ' ' && ch != cont {
				last = x + 1
				break
			}
		}
		var spans Line
		var plainRow []rune
		var run []rune
		runCls := clsEmpty
		for x := 0; x < last; x++ {
			i := c.idx(x, y)
			ch := c.ch[i]
			if ch == cont {
				continue
			}
			cl := c.cls[i]
			plainRow = append(plainRow, ch)
			if cl != runCls && len(run) > 0 {
				spans = append(spans, Span{Text: string(run), Role: roleFor(runCls)})
				run = run[:0]
			}
			runCls = cl
			run = append(run, ch)
		}
		if len(run) > 0 {
			spans = append(spans, Span{Text: string(run), Role: roleFor(runCls)})
		}
		styled = append(styled, spans)
		plain = append(plain, strings.TrimRightFunc(string(plainRow), unicode.IsSpace))
	}
	return styled, plain
}

// roleFor maps a cell class to its public role (mermaid.rs:1615).
func roleFor(cl cls) Role {
	switch cl {
	case clsBorder:
		return RoleBorder
	case clsText:
		return RoleNodeText
	case clsEdge:
		return RoleEdge
	case clsEdgeLabel:
		return RoleEdgeLabel
	default:
		return RolePlain
	}
}

// maskChar decodes direction bits into a light box-drawing glyph (mermaid.rs:1625).
func maskChar(mask uint8) rune {
	switch mask {
	case 0:
		return ' '
	case bitU, bitD, bitU | bitD:
		return '│'
	case bitL, bitR, bitL | bitR:
		return '─'
	case bitD | bitR:
		return '┌'
	case bitD | bitL:
		return '┐'
	case bitU | bitR:
		return '└'
	case bitU | bitL:
		return '┘'
	case bitU | bitD | bitR:
		return '├'
	case bitU | bitD | bitL:
		return '┤'
	case bitD | bitL | bitR:
		return '┬'
	case bitU | bitL | bitR:
		return '┴'
	default:
		return '┼'
	}
}

// dottedChar swaps plain line glyphs for dotted ones; corners and tees stay
// solid (mermaid.rs:1642).
func dottedChar(c rune) rune {
	switch c {
	case '─':
		return '╌'
	case '│':
		return '╎'
	default:
		return c
	}
}

// thickChar swaps plain line glyphs for thick ones (mermaid.rs:1650).
func thickChar(c rune) rune {
	switch c {
	case '─':
		return '━'
	case '│':
		return '┃'
	case '┌':
		return '┏'
	case '┐':
		return '┓'
	case '└':
		return '┗'
	case '┘':
		return '┛'
	case '├':
		return '┣'
	case '┤':
		return '┫'
	case '┬':
		return '┳'
	case '┴':
		return '┻'
	case '┼':
		return '╋'
	default:
		return c
	}
}

// flipGlyphV mirrors a glyph vertically; ├ and ┤ are symmetric and unchanged
// (mermaid.rs:1667).
func flipGlyphV(c rune) rune {
	switch c {
	case '┌':
		return '└'
	case '└':
		return '┌'
	case '┐':
		return '┘'
	case '┘':
		return '┐'
	case '┏':
		return '┗'
	case '┗':
		return '┏'
	case '┓':
		return '┛'
	case '┛':
		return '┓'
	case '╭':
		return '╰'
	case '╰':
		return '╭'
	case '╮':
		return '╯'
	case '╯':
		return '╮'
	case '┬':
		return '┴'
	case '┴':
		return '┬'
	case '┳':
		return '┻'
	case '┻':
		return '┳'
	case '▼':
		return '▲'
	case '▲':
		return '▼'
	case '▽':
		return '△'
	case '△':
		return '▽'
	default:
		return c
	}
}

// flipGlyphH mirrors a glyph horizontally; ┬ and ┴ are symmetric and
// unchanged (mermaid.rs:1693).
func flipGlyphH(c rune) rune {
	switch c {
	case '┌':
		return '┐'
	case '┐':
		return '┌'
	case '└':
		return '┘'
	case '┘':
		return '└'
	case '┏':
		return '┓'
	case '┓':
		return '┏'
	case '┗':
		return '┛'
	case '┛':
		return '┗'
	case '╭':
		return '╮'
	case '╮':
		return '╭'
	case '╰':
		return '╯'
	case '╯':
		return '╰'
	case '├':
		return '┤'
	case '┤':
		return '├'
	case '┣':
		return '┫'
	case '┫':
		return '┣'
	case '▶':
		return '◄'
	case '◄':
		return '▶'
	case '▷':
		return '◁'
	case '◁':
		return '▷'
	default:
		return c
	}
}
