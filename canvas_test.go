// ABOUTME: Tests for the canvas cell model: mask/glyph tables, segment/junction
// ABOUTME: semantics, style finalization, flips, and span/plain line output.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import (
	"reflect"
	"testing"
)

// plainRows renders the canvas mask and returns the plain lines.
func plainRows(c *canvas) []string {
	c.finalizeMask()
	_, plain := c.toLines()
	return plain
}

// Pins the full decode table (mermaid.rs:1625).
func TestMaskCharTable(t *testing.T) {
	cases := map[uint8]rune{
		0:                         ' ',
		bitU:                      '│',
		bitD:                      '│',
		bitU | bitD:               '│',
		bitL:                      '─',
		bitR:                      '─',
		bitL | bitR:               '─',
		bitD | bitR:               '┌',
		bitD | bitL:               '┐',
		bitU | bitR:               '└',
		bitU | bitL:               '┘',
		bitU | bitD | bitR:        '├',
		bitU | bitD | bitL:        '┤',
		bitD | bitL | bitR:        '┬',
		bitU | bitL | bitR:        '┴',
		bitU | bitD | bitL | bitR: '┼',
	}
	for mask, want := range cases {
		if got := maskChar(mask); got != want {
			t.Errorf("maskChar(%04b) = %q, want %q", mask, got, want)
		}
	}
}

// Pins dotted_char (mermaid.rs:1642) and thick_char (mermaid.rs:1650).
func TestDottedAndThickCharTables(t *testing.T) {
	dotted := map[rune]rune{'─': '╌', '│': '╎', '┌': '┌', '┼': '┼', 'x': 'x'}
	for in, want := range dotted {
		if got := dottedChar(in); got != want {
			t.Errorf("dottedChar(%q) = %q, want %q", in, got, want)
		}
	}
	thick := map[rune]rune{
		'─': '━', '│': '┃', '┌': '┏', '┐': '┓', '└': '┗', '┘': '┛',
		'├': '┣', '┤': '┫', '┬': '┳', '┴': '┻', '┼': '╋', '╭': '╭', 'x': 'x',
	}
	for in, want := range thick {
		if got := thickChar(in); got != want {
			t.Errorf("thickChar(%q) = %q, want %q", in, got, want)
		}
	}
}

// Pins flip_glyph_v (mermaid.rs:1667) and flip_glyph_h (mermaid.rs:1693).
func TestFlipGlyphTables(t *testing.T) {
	vPairs := [][2]rune{
		{'┌', '└'}, {'┐', '┘'}, {'┏', '┗'}, {'┓', '┛'},
		{'╭', '╰'}, {'╮', '╯'}, {'┬', '┴'}, {'┳', '┻'},
		{'▼', '▲'}, {'▽', '△'},
	}
	for _, p := range vPairs {
		if flipGlyphV(p[0]) != p[1] || flipGlyphV(p[1]) != p[0] {
			t.Errorf("flipGlyphV must swap %q <-> %q", p[0], p[1])
		}
	}
	// ├ and ┤ are vertically symmetric and must not flip.
	for _, r := range []rune{'├', '┤', '│', '─', 'A'} {
		if flipGlyphV(r) != r {
			t.Errorf("flipGlyphV(%q) must be identity", r)
		}
	}
	hPairs := [][2]rune{
		{'┌', '┐'}, {'└', '┘'}, {'┏', '┓'}, {'┗', '┛'},
		{'╭', '╮'}, {'╰', '╯'}, {'├', '┤'}, {'┣', '┫'},
		{'▶', '◄'}, {'▷', '◁'},
	}
	for _, p := range hPairs {
		if flipGlyphH(p[0]) != p[1] || flipGlyphH(p[1]) != p[0] {
			t.Errorf("flipGlyphH must swap %q <-> %q", p[0], p[1])
		}
	}
	// ┬ and ┴ are horizontally symmetric and must not flip.
	for _, r := range []rune{'┬', '┴', '│', '─', 'A'} {
		if flipGlyphH(r) != r {
			t.Errorf("flipGlyphH(%q) must be identity", r)
		}
	}
}

func TestSegmentsDrawBoxOutline(t *testing.T) {
	c := newCanvas(3, 3)
	c.segH(0, 0, 2)
	c.segV(0, 0, 2)
	c.segV(2, 0, 2)
	want := []string{"┌─┐", "│ │", "│ │"}
	if got := plainRows(c); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A segment endpoint gets only the inward bit; interior cells get both.
func TestSegHEndpointBits(t *testing.T) {
	c := newCanvas(3, 1)
	c.segH(0, 0, 2)
	if c.mask[0] != bitR || c.mask[1] != bitL|bitR || c.mask[2] != bitL {
		t.Errorf("masks = %v", c.mask)
	}
}

// junction merges into an existing border mask (mermaid.rs:1472).
func TestJunctionMergesIntoBorderMask(t *testing.T) {
	c := newCanvas(3, 1)
	c.addBits(1, 0, bitL|bitR)
	c.junction(1, 0, bitD)
	if got := plainRows(c)[0]; got != " ┬" {
		t.Errorf("got %q, want %q", got, " ┬")
	}
}

// addBits skips occupied cells; junction ignores occupancy.
func TestOccupiedCellsBlockAddBitsButNotJunction(t *testing.T) {
	c := newCanvas(2, 1)
	c.blit(newCanvas(1, 1), 0, 0)
	c.addBits(0, 0, bitU|bitD)
	if c.mask[0] != 0 {
		t.Fatalf("addBits must skip occupied cells, mask = %v", c.mask)
	}
	c.junction(0, 0, bitU|bitD)
	if got := plainRows(c)[0]; got != "│" {
		t.Errorf("got %q, want %q", got, "│")
	}
}

// An explicitly set char survives finalizeMask (mermaid.rs:1513).
func TestSetCharWinsOverMask(t *testing.T) {
	c := newCanvas(1, 1)
	c.addBits(0, 0, bitL|bitR)
	c.set(0, 0, '▼', clsEdge)
	if got := plainRows(c)[0]; got != "▼" {
		t.Errorf("got %q, want %q", got, "▼")
	}
}

// Style bytes match exactly: pure dot renders dotted, any mix stays plain.
func TestStyleExactMatch(t *testing.T) {
	c := newCanvas(3, 3)
	c.curStyle = styDot
	c.segH(1, 0, 2)
	c.curStyle = stySolid
	c.segV(1, 0, 2)
	want := []string{" │", "╌┼╌", " │"}
	if got := plainRows(c); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestThickStyle(t *testing.T) {
	c := newCanvas(1, 2)
	c.curStyle = styThick
	c.segV(0, 0, 1)
	want := []string{"┃", "┃"}
	if got := plainRows(c); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A zero-length segment writes no mask bits but still reclasses the cell to
// Edge (add_bits with bits == 0, mermaid.rs:1440).
func TestZeroLengthSegmentReclassesCell(t *testing.T) {
	c := newCanvas(2, 1)
	c.set(1, 0, 'A', clsText)
	c.segV(0, 0, 0)
	c.finalizeMask()
	styled, plain := c.toLines()
	if plain[0] != " A" {
		t.Fatalf("plain = %q", plain[0])
	}
	want := Line{{Text: " ", Role: RoleEdge}, {Text: "A", Role: RoleNodeText}}
	if !reflect.DeepEqual(styled[0], want) {
		t.Errorf("styled = %#v, want %#v", styled[0], want)
	}
}

// Span runs are keyed by class; CONT cells vanish; plain rows right-trim;
// blank rows keep a full-width styled line (mermaid.rs:1572).
func TestToLinesSpansContAndTrim(t *testing.T) {
	c := newCanvas(6, 2)
	c.set(0, 0, 'A', clsText)
	c.set(1, 0, '日', clsText)
	c.set(2, 0, cont, clsText)
	c.set(4, 0, '│', clsEdge)
	styled, plain := c.toLines()
	if want := []string{"A日 │", ""}; !reflect.DeepEqual(plain, want) {
		t.Fatalf("plain = %q, want %q", plain, want)
	}
	wantRow0 := Line{
		{Text: "A日", Role: RoleNodeText},
		{Text: " ", Role: RolePlain},
		{Text: "│", Role: RoleEdge},
	}
	if !reflect.DeepEqual(styled[0], wantRow0) {
		t.Errorf("styled row 0 = %#v, want %#v", styled[0], wantRow0)
	}
	wantRow1 := Line{{Text: "      ", Role: RolePlain}}
	if !reflect.DeepEqual(styled[1], wantRow1) {
		t.Errorf("styled row 1 = %#v, want %#v", styled[1], wantRow1)
	}
}

func TestFlipVerticalSwapsRowsAndGlyphs(t *testing.T) {
	c := newCanvas(2, 2)
	c.set(0, 0, '┌', clsBorder)
	c.set(1, 0, '▼', clsEdge)
	c.flipVertical()
	_, plain := c.toLines()
	if want := []string{"", "└▲"}; !reflect.DeepEqual(plain, want) {
		t.Errorf("plain = %q, want %q", plain, want)
	}
}

func TestFlipHorizontalRestoresTextRunOrder(t *testing.T) {
	c := newCanvas(5, 1)
	c.set(0, 0, 'A', clsText)
	c.set(1, 0, 'B', clsText)
	c.set(4, 0, '▶', clsEdge)
	c.flipHorizontal()
	_, plain := c.toLines()
	if plain[0] != "◄  AB" {
		t.Errorf("plain = %q, want %q", plain[0], "◄  AB")
	}
}

// Adjacent Text and EdgeLabel runs reverse separately (runs are keyed by the
// exact class value, mermaid.rs:1558).
func TestFlipHorizontalKeepsAdjacentRunsSeparate(t *testing.T) {
	c := newCanvas(2, 1)
	c.set(0, 0, 'A', clsText)
	c.set(1, 0, 'B', clsEdgeLabel)
	c.flipHorizontal()
	_, plain := c.toLines()
	if plain[0] != "BA" {
		t.Errorf("plain = %q, want %q", plain[0], "BA")
	}
}

func TestBlitCopiesPlanesAndMarksOccupied(t *testing.T) {
	sub := newCanvas(2, 1)
	sub.set(0, 0, 'X', clsText)
	sub.addBits(1, 0, bitR)
	c := newCanvas(4, 1)
	c.blit(sub, 1, 0)
	if c.ch[1] != 'X' || c.cls[1] != clsText {
		t.Errorf("ch/cls not copied: %q %v", c.ch[1], c.cls[1])
	}
	if c.style[2] != stySolid {
		t.Errorf("style not copied: %v", c.style)
	}
	if c.mask[2] != 0 {
		t.Errorf("mask must not be copied: %v", c.mask)
	}
	occupied := []bool{false, true, true, false}
	if !reflect.DeepEqual(c.occupied, occupied) {
		t.Errorf("occupied = %v, want %v", c.occupied, occupied)
	}
}

func TestOutOfBoundsWritesAreIgnored(t *testing.T) {
	c := newCanvas(2, 2)
	c.set(5, 5, 'X', clsText)
	c.addBits(2, 0, bitU)
	c.junction(0, 2, bitU)
	c.set(-1, 0, 'X', clsText)
	c.addBits(0, -1, bitU)
	c.junction(-1, -1, bitU)
	_, plain := c.toLines()
	if want := []string{"", ""}; !reflect.DeepEqual(plain, want) {
		t.Errorf("plain = %q, want blank canvas", plain)
	}
}

func TestRoleForMapping(t *testing.T) {
	cases := map[cls]Role{
		clsEmpty:     RolePlain,
		clsBorder:    RoleBorder,
		clsText:      RoleNodeText,
		clsEdge:      RoleEdge,
		clsEdgeLabel: RoleEdgeLabel,
	}
	for in, want := range cases {
		if got := roleFor(in); got != want {
			t.Errorf("roleFor(%v) = %v, want %v", in, got, want)
		}
	}
}
