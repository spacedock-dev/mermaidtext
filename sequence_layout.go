// ABOUTME: Sequence-diagram layout: lifeline column solving, note geometry,
// ABOUTME: and canvas drawing of participant boxes, messages, notes, dividers.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

import "sort"

// satSub is saturating subtraction: usize semantics clamp at zero.
func satSub(a, b int) int {
	if a < b {
		return 0
	}
	return a - b
}

// divCeil divides rounding up, for positive operands (Rust usize::div_ceil).
func divCeil(a, b int) int {
	return (a + b - 1) / b
}

// shape selects a node box's corner glyphs (mermaid.rs:95). Diamond draws
// with rounded corners exactly like Round (mermaid.rs:2716).
type shape uint8

const (
	shapeRect shape = iota
	shapeRound
	shapeDiamond
)

// placed is a node's canvas footprint: origin, size, connection center, and
// rank (mermaid.rs:1719).
type placed struct {
	x, y, w, h, cx, cy, rank int
}

// drawBox draws a box with fitted, centered label lines, marking its whole
// footprint occupied so later mask segments skip it (mermaid.rs:2710).
func drawBox(c *canvas, p placed, lines []string, sh shape) {
	right := p.x + p.w - 1
	bottom := p.y + p.h - 1

	tl, tr, bl, br := '┌', '┐', '└', '┘'
	if sh == shapeRound || sh == shapeDiamond {
		tl, tr, bl, br = '╭', '╮', '╰', '╯'
	}
	c.set(p.x, p.y, tl, clsBorder)
	c.set(right, p.y, tr, clsBorder)
	c.set(p.x, bottom, bl, clsBorder)
	c.set(right, bottom, br, clsBorder)

	for cx := p.x + 1; cx < right; cx++ {
		c.addBits(cx, p.y, bitL|bitR)
		c.addBits(cx, bottom, bitL|bitR)
	}
	for cy := p.y + 1; cy < bottom; cy++ {
		c.addBits(p.x, cy, bitU|bitD)
		c.addBits(right, cy, bitU|bitD)
	}

	for cy := p.y; cy <= bottom; cy++ {
		for cx := p.x; cx <= right; cx++ {
			if c.inBounds(cx, cy) {
				c.occupied[c.idx(cx, cy)] = true
			}
		}
	}

	inner := max(satSub(p.w, 2*pad+2), 1)
	for li, line := range lines {
		row := p.y + 1 + li
		text := fitLabel(line, inner)
		tw := stringWidth(text)
		textX := p.x + 1 + pad + satSub(inner, tw)/2
		cur := textX
		for _, ch := range text {
			cw := max(charWidth(ch), 1)
			c.set(cur, row, ch, clsText)
			// Wide glyphs (CJK, emoji) own a second column; mark it as a
			// continuation so the line builder doesn't emit a stray space.
			for k := 1; k < cw; k++ {
				c.set(cur+k, row, cont, clsText)
			}
			cur += cw
		}
	}
}

// noteGeometry returns the left column and total width of a 3-row note box
// (mermaid.rs:3244). Over boxes center on the anchored span; Left/Right
// boxes leave a one-cell gap beside the lifeline, clamped at column zero.
func noteGeometry(xs []int, anchor noteAnchor, textW int) (int, int) {
	switch anchor.kind {
	case anchorOver:
		center := (xs[anchor.a] + xs[anchor.b]) / 2
		w := max(xs[anchor.b]-xs[anchor.a]+5, textW+2*pad+2)
		return satSub(center, w/2), w
	case anchorLeft:
		w := textW + 2*pad + 2
		return satSub(xs[anchor.a], 2+w-1), w
	default:
		return xs[anchor.a] + 2, textW + 2*pad + 2
	}
}

// layoutSequence renders a parsed sequence to art (mermaid.rs:3259). It
// returns FallbackTooWide when the canvas exceeds maxWidth (checked first;
// maxWidth <= 0 is unbounded) and FallbackOversize when the cell count
// exceeds maxCanvasCells.
func layoutSequence(seq *sequence, maxWidth int) (Art, FallbackReason) {
	n := len(seq.labels)
	labels := make([]string, n)
	boxW := make([]int, n)
	for i, l := range seq.labels {
		labels[i] = fitLabel(l, wrapWidth)
		boxW[i] = max(stringWidth(labels[i]), 1) + 2*pad + 2
	}
	const boxH = 3

	// Minimum gaps between adjacent lifelines: half of each neighbor box
	// plus one, at least seqGap (mermaid.rs:3278).
	gaps := make([]int, satSub(n, 1))
	for i := range gaps {
		gaps[i] = max(seqGap, divCeil(boxW[i], 2)+divCeil(boxW[i+1], 2)+1)
	}

	// Width requirements per item, in item order (mermaid.rs:3282).
	type gapReq struct{ l, r, need int }
	var reqs []gapReq
	for _, it := range seq.items {
		switch it.kind {
		case seqItemMessage:
			tw := stringWidth(it.text)
			if it.from != it.to {
				l, r := min(it.from, it.to), max(it.from, it.to)
				reqs = append(reqs, gapReq{l, r, max(tw+2, 4)})
			} else if it.from+1 < n {
				// A self-message on the last participant has no right
				// neighbor; the canvas-width pass widens for it instead.
				reqs = append(reqs, gapReq{it.from, it.from + 1, 5 + tw + 2})
			}
		case seqItemNote:
			tw := stringWidth(it.text)
			a := it.anchor
			switch {
			case a.kind == anchorOver && a.a < a.b:
				reqs = append(reqs, gapReq{a.a, a.b, satSub(tw, 1)})
			case a.kind == anchorOver:
				half := divCeil(tw+4, 2) + 2
				if a.a > 0 {
					reqs = append(reqs, gapReq{a.a - 1, a.a, half})
				}
				if a.a+1 < n {
					reqs = append(reqs, gapReq{a.a, a.a + 1, half})
				}
			case a.kind == anchorLeft && a.a > 0:
				reqs = append(reqs, gapReq{a.a - 1, a.a, tw + 7})
			case a.kind == anchorRight && a.a+1 < n:
				reqs = append(reqs, gapReq{a.a, a.a + 1, tw + 7})
			}
		}
	}
	// Resolve narrow spans first; the sort must be stable so equal-width
	// spans keep item order or columns shift (mermaid.rs:3315). Each
	// deficit lands entirely in the rightmost gap of its span.
	sort.SliceStable(reqs, func(i, j int) bool {
		return reqs[i].r-reqs[i].l < reqs[j].r-reqs[j].l
	})
	for _, rq := range reqs {
		cur := 0
		for _, g := range gaps[rq.l:rq.r] {
			cur += g
		}
		if cur < rq.need {
			gaps[rq.r-1] += rq.need - cur
		}
	}

	xs := make([]int, n)
	xs[0] = boxW[0] / 2
	for i := 1; i < n; i++ {
		xs[i] = xs[i-1] + gaps[i-1]
	}

	canvasW := xs[n-1] + divCeil(boxW[n-1], 2) + 1
	for _, it := range seq.items {
		switch {
		case it.kind == seqItemMessage && it.from == it.to:
			canvasW = max(canvasW, xs[it.from]+5+stringWidth(it.text)+1)
		case it.kind == seqItemNote:
			x, w := noteGeometry(xs, it.anchor, stringWidth(it.text))
			canvasW = max(canvasW, x+w+1)
		case it.kind == seqItemDivider:
			canvasW = max(canvasW, stringWidth(it.text)+4)
		}
	}

	rows := make([]int, 0, len(seq.items))
	y := boxH + 1
	for _, it := range seq.items {
		rows = append(rows, y)
		switch it.kind {
		case seqItemMessage:
			switch {
			case it.from == it.to:
				y += 4
			case it.text != "":
				y += 3
			default:
				y += 2
			}
		case seqItemNote:
			y += 4
		case seqItemDivider:
			y += 2
		}
	}
	bottomTop := y
	canvasH := bottomTop + boxH

	if maxWidth > 0 && canvasW > maxWidth {
		return Art{}, FallbackTooWide
	}
	// Overflow-free equivalent of canvasW*canvasH > maxCanvasCells.
	if canvasW > maxCanvasCells/canvasH {
		return Art{}, FallbackOversize
	}

	c := newCanvas(canvasW, canvasH)
	for i := 0; i < n; i++ {
		for _, by := range [2]int{0, bottomTop} {
			p := placed{
				x:  satSub(xs[i], boxW[i]/2),
				y:  by,
				w:  boxW[i],
				h:  boxH,
				cx: xs[i],
				cy: by + 1,
			}
			drawBox(c, p, labels[i:i+1], shapeRect)
		}
	}
	// Note boxes are drawn before the lifelines so seg_v skips their
	// occupied cells: lifelines pass behind notes (mermaid.rs:3396).
	for k, it := range seq.items {
		if it.kind != seqItemNote {
			continue
		}
		x, w := noteGeometry(xs, it.anchor, stringWidth(it.text))
		p := placed{x: x, y: rows[k], w: w, h: 3, cx: x + w/2, cy: rows[k] + 1}
		drawBox(c, p, []string{it.text}, shapeRect)
	}
	for _, x := range xs {
		c.junction(x, boxH-1, bitD)
		c.segV(x, boxH, bottomTop-1)
		c.junction(x, bottomTop, bitU)
	}

	for k, it := range seq.items {
		r := rows[k]
		switch it.kind {
		case seqItemMessage:
			lineCh := '─'
			if it.dashed {
				lineCh = '╌'
			}
			if it.from == it.to {
				x := xs[it.from]
				c.junction(x, r, bitR)
				c.set(x+1, r, lineCh, clsEdge)
				c.set(x+2, r, lineCh, clsEdge)
				c.set(x+3, r, '╮', clsEdge)
				c.set(x+3, r+1, '│', clsEdge)
				headCh := '◄'
				if it.head == seqHeadCross {
					headCh = '×'
				}
				c.set(x+1, r+2, headCh, clsEdge)
				c.set(x+2, r+2, lineCh, clsEdge)
				c.set(x+3, r+2, '╯', clsEdge)
				if it.text != "" {
					drawSeqText(c, it.text, x+5, r+1, clsText)
				}
			} else {
				x0, x1 := xs[it.from], xs[it.to]
				rightward := x1 > x0
				arrowRow := r
				if it.text != "" {
					arrowRow = r + 1
				}
				lo, hi := min(x0, x1), max(x0, x1)
				jBits := bitL
				if rightward {
					jBits = bitR
				}
				c.junction(x0, arrowRow, jBits)
				for x := lo + 1; x < hi; x++ {
					c.set(x, arrowRow, lineCh, clsEdge)
				}
				var headCh rune
				switch {
				case it.head == seqHeadCross:
					headCh = '×'
				case rightward:
					headCh = '▶'
				default:
					headCh = '◄'
				}
				// The head sits one cell short of the target lifeline,
				// which itself stays a plain '│'.
				headX := x1 + 1
				if rightward {
					headX = x1 - 1
				}
				c.set(headX, arrowRow, headCh, clsEdge)
				if it.text != "" {
					span := hi - lo - 1
					t := fitLabel(it.text, max(span, 1))
					tx := lo + 1 + satSub(span, stringWidth(t))/2
					drawSeqText(c, t, tx, r, clsText)
				}
			}
		case seqItemDivider:
			// A full-width rule severs every lifeline on this row; the
			// label overwrites it from column 2 with one space of padding.
			for x := 0; x < canvasW; x++ {
				c.set(x, r, '─', clsEdge)
			}
			t := fitLabel(it.text, satSub(canvasW, 4))
			drawSeqText(c, " "+t+" ", 2, r, clsEdgeLabel)
		}
	}

	c.finalizeMask()
	styled, plainLines := c.toLines()
	// An all-blank row keeps a full-width styled line of spaces upstream
	// while its plain line trims to ""; empty the styled line so the
	// span-concat == plain invariant holds at the Art boundary.
	for i, p := range plainLines {
		if p == "" {
			styled[i] = nil
		}
	}
	return Art{
		Lines:       styled,
		PlainLines:  plainLines,
		DiagramType: "sequenceDiagram",
	}, FallbackNone
}

// drawSeqText writes free-floating text, zeroing the mask under every cell
// so spaces truly blank lifeline bits, and marking wide-glyph continuation
// cells (mermaid.rs:3488). Zero-width chars occupy one cell here.
func drawSeqText(c *canvas, text string, x, y int, cl cls) {
	cur := x
	for _, ch := range text {
		cw := max(charWidth(ch), 1)
		for k := 0; k < cw; k++ {
			if c.inBounds(cur+k, y) {
				c.mask[c.idx(cur+k, y)] = 0
			}
			g := ch
			if k > 0 {
				g = cont
			}
			c.set(cur+k, y, g, cl)
		}
		cur += cw
	}
}
