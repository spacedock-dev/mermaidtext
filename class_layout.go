// ABOUTME: Class/ER compartment rendering: three-section node boxes with
// ABOUTME: annotation and generics title lines, drawn over the shared layout.
// Derived from crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0). See THIRD_PARTY_NOTICES.md.

package mermaidtext

// renderClass lays out a class or ER graph with compartment boxes and
// converts the canvas to art (mermaid.rs:1351). Every node gets exactly three
// sections: a title — an optional «annotation» line above the
// generics-converted node label — then attributes, then methods. BT/RL flip
// the finished canvas like the flowchart path.
func renderClass(g *graph, infos []classInfo, maxWidth int) (Art, oversize) {
	extras := make([]nodeExtra, len(g.nodes))
	for i, nd := range g.nodes {
		var title []string
		if infos[i].hasAnnotation {
			title = append(title, "«"+infos[i].annotation+"»")
		}
		title = append(title, displayGenerics(nd.label))
		extras[i].compartments = [][]string{title, infos[i].attrs, infos[i].methods}
	}
	c, ov := layoutCanvas(g, extras, maxWidth)
	if ov != oversizeNone {
		return Art{}, ov
	}
	switch g.dir {
	case dirUp:
		c.flipVertical()
	case dirLeft:
		c.flipHorizontal()
	}
	return canvasArt(c), oversizeNone
}

// drawClassBox draws a rectangular node box whose non-empty sections stack
// top to bottom separated by ├─┤ rules (mermaid.rs:2104). Title lines
// (section index 0) center; other sections left-align. Lines fit to the inner
// width and write through drawSeqText, which zeroes the mask under the text.
func drawClassBox(c *canvas, p *placed, sections [][]string) {
	drawBox(c, p, nil, shapeRect)
	inner := max(satSub(p.w, 2*pad+2), 1)
	row := p.y + 1
	first := true
	for si, section := range sections {
		if len(section) == 0 {
			continue
		}
		if !first {
			c.set(p.x, row, '├', clsBorder)
			for x := p.x + 1; x < p.x+p.w-1; x++ {
				c.set(x, row, '─', clsBorder)
			}
			c.set(p.x+p.w-1, row, '┤', clsBorder)
			row++
		}
		first = false
		for _, line := range section {
			text := fitLabel(line, inner)
			tx := p.x + 1 + pad
			if si == 0 {
				tx += satSub(inner, stringWidth(text)) / 2
			}
			drawSeqText(c, text, tx, row, clsText)
			row++
		}
	}
}
