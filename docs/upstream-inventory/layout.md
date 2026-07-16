# Upstream inventory: layout engine (mermaid.rs lines 1351-3005)

Source: `/Users/clkao/git/spacedock-research/mermaidtext/upstream/mermaid.rs`
(xai-org/grok-build @ b189869, Apache-2.0). Line anchors refer to that file.

Constants referenced from outside this range (for context; owned by another
section's inventory): `MAX_LABEL = 28` (mermaid.rs:29), `PAD = 1` (:30),
`GAP_X = 3` (:31), `GAP_Y = 2` (:32), `WRAP_WIDTH = 24` (:35),
`MAX_LINES = 4` (:36), `LABEL_BREAK_CHARS = ['_','-','.','/']` (:41),
`CONT = '\u{0}'` (NUL sentinel, :43), `MAX_CANVAS_CELLS = 1 << 21`
(= 2_097_152, :48). `char_width(c)` (:50) is `UnicodeWidthChar::width(c)
.unwrap_or(0)` — control/zero-width chars are width 0. `draw_seq_text`
(:3488) is used by `draw_class_box`/`draw_frame`: for each char it writes the
char at column 0 and `CONT` in the remaining `char_width(c).max(1)-1`
columns, and it ZEROES `mask` at every written cell (bounds-checked), with
the given `Cls`.

## render_class — mermaid.rs:1351

Signature: `fn render_class(graph: &Graph, infos: &[ClassInfo], styles: &MermaidStyles, max_width: Option<usize>) -> Result<MermaidArt, Oversize>`

For each node (zipped positionally with `infos`), builds a
`NodeExtra::Compartments(vec![title, attrs, methods])` where `title` is:
optional `«annotation»` line (guillemets U+00AB/U+00BB around
`info.annotation`) followed by `display_generics(&node.label)` (mermaid.rs:1364-1366).
`title` is therefore never empty. `attrs` and `methods` are cloned as-is from
`ClassInfo`. Calls `layout_canvas(graph, &extras, max_width)`, then flips the
canvas: `Dir::Up` → `flip_vertical`, `Dir::Left` → `flip_horizontal`, other
dirs unchanged (mermaid.rs:1371-1375). Returns `MermaidArt` from
`canvas.to_lines(styles)`.

## Direction bit constants — mermaid.rs:1383-1386

`U: u8 = 1`, `D: u8 = 2`, `L: u8 = 4`, `R: u8 = 8`. These are OR-ed into
`Canvas.mask` and decoded by `mask_char`.

## Cls enum — mermaid.rs:1388-1395

`enum Cls { Empty, Border, Text, Edge, EdgeLabel }`, Copy + PartialEq. Used
per-cell to pick a style in `to_lines` and to find text runs in
`flip_horizontal`.

## Style bits — mermaid.rs:1397-1399

`STY_DOT = 1`, `STY_THICK = 2`, `STY_SOLID = 4`. OR-ed per cell into
`Canvas.style`. Note `finalize_mask` matches the accumulated byte EXACTLY:
only a cell whose style is exactly `STY_DOT` renders dotted, exactly
`STY_THICK` renders thick; any mix (e.g. dotted crossing solid → 5) falls
through to the plain glyph.

## Canvas — mermaid.rs:1401-1613

Fields (:1401-1410): `w`, `h`, and five parallel `w*h` row-major vectors:
`ch: Vec<char>` (init `' '`), `cls: Vec<Cls>` (init `Empty`), `mask: Vec<u8>`
(init 0), `style: Vec<u8>` (init 0), `occupied: Vec<bool>` (init false);
plus `cur_style: u8` (init `STY_SOLID`).

### Canvas::new — mermaid.rs:1413
Allocates `w*h` cells as above.

### Canvas::idx — mermaid.rs:1427
`y * w + x`.

### Canvas::set — mermaid.rs:1431
Bounds-checked (`x >= w || y >= h` → no-op). Writes `ch` and `cls` ONLY.
Does not touch `mask`, `style`, or `occupied`. A previously masked cell that
gets `set` keeps its mask bits, but `finalize_mask` skips it because
`ch != ' '`.

### Canvas::add_bits — mermaid.rs:1440
Bounds-checked. If `occupied[i]` → return (edges cannot draw over node
interiors or blitted sub-canvases). Otherwise `mask[i] |= bits`,
`style[i] |= cur_style`, and `cls[i] = Edge` unless it is already `Border`.
Note: called with `bits == 0` it still ORs the style and reclasses the cell
to `Edge` (happens for degenerate 1-cell segments); mask stays 0 so no glyph
appears, but the cell's class changes, which can move styled-span boundaries
(plain output unaffected).

### Canvas::blit — mermaid.rs:1455
Copies `ch`, `cls`, `style` from the sub-canvas cell-by-cell at offset
(ox, oy), bounds-clipped per cell, and sets `occupied = true` on every
destination cell (even where the sub cell is blank). Does NOT copy `mask`
(sub-canvases are already finalized).

### Canvas::junction — mermaid.rs:1472
Like `add_bits` but IGNORES `occupied` and does NOT touch `style`:
`mask[i] |= bits`; `cls = Edge` unless `Border`. Used to punch an edge
connection through a box border cell (which is occupied). Because the border
cell's char is still `' '` (borders are mask-drawn), `finalize_mask` renders
the merged mask (e.g. bottom border `L|R` plus junction `D` → `┬`). The
junction cell's line-style comes from whatever was OR-ed there when the box
border was drawn (nodes draw with `cur_style = STY_SOLID`).

### Canvas::seg_v — mermaid.rs:1483
`(a,b) = (min,max)(y0,y1)`; for `y in a..=b` add bits `U` if `y > a` plus
`D` if `y < b` at column x. Endpoints get only the inward bit; if `a == b`
the single cell gets bits 0 (see add_bits note).

### Canvas::seg_h — mermaid.rs:1497
Same along a row: `L` if `x > a`, `R` if `x < b`.

### Canvas::finalize_mask — mermaid.rs:1511
For every cell with `mask != 0 && ch == ' '`: `c = mask_char(mask)`, then
`ch =` `dotted_char(c)` if `style == STY_DOT` (exact), `thick_char(c)` if
`style == STY_THICK` (exact), else `c`. Cells whose `ch` was explicitly
`set` (arrowheads, text) win over the mask.

### Canvas::flip_vertical — mermaid.rs:1526
For `y in 0..h/2`, swaps row y with row `h-1-y` cell-wise, swapping `ch` and
`cls` only (`mask`/`style`/`occupied` are stale post-finalize and ignored).
Then maps every char through `flip_glyph_v`. Within-row text order is
untouched, so labels stay readable.

### Canvas::flip_horizontal — mermaid.rs:1542
For each row, swaps column x with `w-1-x` for `x in 0..w/2` (`ch`, `cls`),
then maps every char through `flip_glyph_h`, then restores text reading
order: scan each row left-to-right; on a cell whose class is `Text` or
`EdgeLabel`, extend a run while consecutive cells have the SAME class value
(a Text run and an adjacent EdgeLabel run are separate runs), and reverse
`ch[start..end]` in place (indices contiguous, row-major). Note a wide glyph
plus its `CONT` cell inside a run ends up as `CONT` **before** the glyph
after reversal; `to_lines` skips `CONT` wherever it appears so the plain
text still reads correctly, but the glyph's column shifts by cw-1.

### Canvas::to_lines — mermaid.rs:1572
Returns `(Vec<Line<'static>>, Vec<String>)` (styled, plain). Per row:

1. Compute `last`: scan x from `w-1` down; first cell with
   `ch != ' ' && ch != CONT` sets `last = x+1` and stops. If the whole row is
   spaces/CONT, `last` stays `w` (NOT 0) — the styled line then contains the
   full row of spaces, while the plain line trims to "".
2. Walk `x in 0..last`. `CONT` cells are skipped entirely: not appended to
   plain, not appended to a run, and their class never flushes a span.
   Otherwise push `ch` to `plain_row`; if `cls != run_cls` and the current
   run is non-empty, flush a `Span::styled(run, style_for(run_cls, styles))`
   and start a new run. Runs are keyed by class only, not by line style.
3. Flush the final run; `plain` row is `plain_row.trim_end()` (trailing
   whitespace stripped; styled line keeps interior/trailing spaces up to
   `last`).

Initial `run_cls` is `Cls::Empty`; since the run is empty no bogus span is
flushed at the first cell.

## style_for — mermaid.rs:1615

`Empty → Style::default()`, `Border → styles.border`,
`Text → styles.node_text`, `Edge → styles.edge`,
`EdgeLabel → styles.edge_label`.

## mask_char — mermaid.rs:1625

Exact table (m is the OR of U/D/L/R):
- 0 → `' '`
- `U`, `D`, or `U|D` → `│`
- `L`, `R`, or `L|R` → `─`
- `D|R` → `┌`; `D|L` → `┐`; `U|R` → `└`; `U|L` → `┘`
- `U|D|R` → `├`; `U|D|L` → `┤`; `D|L|R` → `┬`; `U|L|R` → `┴`
- everything else (only `U|D|L|R` = 15 remains) → `┼`

## dotted_char — mermaid.rs:1642

`─` → `╌` (U+254C), `│` → `╎` (U+254E), all else unchanged (corners/tees
stay solid on dotted lines).

## thick_char — mermaid.rs:1650

`─`→`━`, `│`→`┃`, `┌`→`┏`, `┐`→`┓`, `└`→`┗`, `┘`→`┛`, `├`→`┣`, `┤`→`┫`,
`┬`→`┳`, `┴`→`┻`, `┼`→`╋`, else unchanged.

## flip_glyph_v — mermaid.rs:1667

Bidirectional swaps: `┌↔└`, `┐↔┘`, `┏↔┗`, `┓↔┛`, `╭↔╰`, `╮↔╯`, `┬↔┴`,
`┳↔┻`, `▼↔▲` (U+25BC/U+25B2), `▽↔△` (U+25BD/U+25B3), else unchanged.
`├`/`┤` are intentionally NOT flipped (vertically symmetric).

## flip_glyph_h — mermaid.rs:1693

Swaps: `┌↔┐`, `└↔┘`, `┏↔┓`, `┗↔┛`, `╭↔╮`, `╰↔╯`, `├↔┤`, `┣↔┫`,
`▶↔◄` (U+25B6 ↔ U+25C4 — note the left glyph is the POINTER, not U+25C0),
`▷↔◁` (U+25B7/U+25C1), else unchanged. `┬`/`┴` not flipped.

## Placed — mermaid.rs:1719

`{ x, y, w, h, cx, cy, rank }` — top-left, box size, center coordinates,
rank index. All `usize`.

## NodeSizes — mermaid.rs:1729

`box_w`/`box_h`: drawn box size. `lay_w`/`lay_h`: layout footprint including
self-loop reservations. `extra_h`: 2 if the node has a self-loop else 0.
`self_label_w`: max self-loop label width (capped at MAX_LABEL) else 0.

## layout_flowchart — mermaid.rs:1738

All extras `NodeExtra::Plain`; `layout_canvas`; same Up/Left flip as
`render_class`; `to_lines`.

## NodeExtra — mermaid.rs:1757

`Plain` (wrapped label in a box), `Frame(Canvas)` (pre-rendered sub-canvas
inside a titled frame — used for subgraphs), `Compartments(Vec<Vec<String>>)`
(class/ER boxes).

## layout_canvas — mermaid.rs:1763 (master TD/LR layout)

Signature: `fn layout_canvas(graph: &Graph, extras: &[NodeExtra], max_width: Option<usize>) -> Result<Canvas, Oversize>`

1. `n == 0` → `Err(Oversize::Cells)` (:1769).
2. `ranks = compute_ranks(graph)`; `max_rank = max(ranks)` (0 if empty).
3. `by_rank`: buckets filled in NODE INDEX order (:1776-1779), then
   `order_ranks` reorders within ranks.
4. `wrapped[i] = wrap_label(label, WRAP_WIDTH=24, MAX_LINES=4)` for every
   node, even Frame/Compartments nodes (unused there).
5. `box_w[i]` (:1787-1815):
   - Frame(sub): `title_w = fit_label(label, 24).width()`;
     `(sub.w + 2).max(title_w + 4)`.
   - Compartments: max display width over ALL lines of ALL sections
     (`.max().unwrap_or(1).max(1)`) `+ 2*PAD + 2` (= +4).
   - Plain: max width of wrapped lines (same unwrap/max dance) `+ 4`.
6. `box_h[i]` (:1816-1825):
   - Frame: `sub.h + 2`.
   - Compartments: `sum(section lens) + (nonempty_sections - 1).sat + 2`.
   - Plain: `wrapped.len() + 2`.
7. Self-loops (:1827-1841): for each edge with `from == to`,
   `extra_h[from] = 2` and `self_label_w[from] = max(existing,
   label.width().min(28))` if labeled. Any node with `extra_h > 0` gets
   `box_w = box_w.max(7)`.
8. `lay_w[i] = box_w + (self_label_w>0 ? 2*(self_label_w+3) : 0)` —
   symmetric slack on both sides. `lay_h[i] = box_h + extra_h`.
9. `vertical = dir in {Down, Up}` (:1876). `plan = place_td(...)` if
   vertical else `place_lr(...)`; both fill `placed`.
10. Oversize checks (:1884-1891): if `max_width` given and
    `canvas_w > max_width` → `Err(Oversize::Width)` (height never checked
    against max_width). If `canvas_w.saturating_mul(canvas_h) >
    MAX_CANVAS_CELLS (1<<21)` → `Err(Oversize::Cells)`.
11. Draw all nodes in node-index order (:1894-1909): Frame → `draw_frame`,
    Compartments → `draw_class_box`, Plain →
    `draw_box(canvas, placed, wrapped, shape)`.
12. Draw all edges in edge order (:1910-1930). Per edge set
    `canvas.cur_style` = `STY_SOLID`/`STY_DOT`/`STY_THICK` from
    `edge.line`. Self edge → `route_self`. Else `adjacent = to.rank ==
    from.rank + 1`; `bus = plan.band_end[from.rank] + plan.edge_bus[i]`;
    `lane = plan.lane_base + plan.edge_lane[i]`; dispatch:
    (vertical, adjacent) → `route_forward`; (vertical, !adjacent) →
    `route_back`; (!vertical, adjacent) → `route_forward_lr`;
    (!vertical, !adjacent) → `route_back_lr`. Note both `bus` and `lane` are
    computed for every edge; only the relevant one is meaningful (the other
    array holds default 0).
13. `finalize_mask()`; return canvas.

Node draw happens before edges, so box interiors are `occupied` and edge
`add_bits` cannot enter them; `junction` punches exit/entry bits through
borders.

## Item — mermaid.rs:1936

`enum Item { Node(usize), Group(usize) }` — Copy, Eq, Hash (HashMap key in
`build_scope`/`render_grouped`).

## render_grouped — mermaid.rs:1942

Signature: `fn render_grouped(graph, styles, max_width) -> Result<MermaidArt, Oversize>`

1. `proxy: HashMap<node_idx, group_idx>` (:1947-1952): for each group in
   group-index order, if `graph.index` maps the group's id to a node index,
   that node becomes a proxy for the group (edges written against the group
   id). Later groups with the same id overwrite earlier entries.
2. `group_chain(g)` (:1954): walk `parent` links upward collecting group
   indices, then reverse → root-first chain.
3. `endpoint(n)` (:1964): proxy node → `(Item::Group(gi),
   group_chain(groups[gi].parent))`; else `(Item::Node(n),
   group_chain(node_group[n]))`.
4. Edge scoping (:1971-1999): for each edge (index ei, in edge order):
   `k` = length of common prefix of the two chains (`zip` + `take_while`,
   so limited by the shorter chain). `scope = None` if `k == 0` else
   `Some(chain_f[k-1])`. Endpoint `f` is lifted to `Item::Group(chain_f[k])`
   when its chain is deeper than k (i.e. the edge attaches to the child
   group at the scope boundary), otherwise the original item; same for `t`.
   Group items are marked `referenced`. `(f, t, ei)` is appended to
   `scope_edges[scope]` (per-scope order = original edge order).
5. `direct_nodes[group_opt]` (:2001-2006): non-proxy nodes bucketed by
   `node_group`, in node-index order.
6. `keep` (:2007-2013): iterate `gi` from highest index to 0:
   `keep[gi] = has direct nodes || exists c with groups[c].parent ==
   Some(gi) && keep[c] || referenced[gi]`. This is only correct when
   children have higher indices than parents (true for the parser's
   creation order); the port must preserve this reverse-index sweep.
7. `build_scope(graph, None, ..., max_width)`; Up/Left flip; `to_lines`.

HashMaps here are only used via `get`/`contains_key`/`entry` — no map
iteration, so no hash-order nondeterminism.

## build_scope — mermaid.rs:2028

Signature: `fn build_scope(graph, scope: Option<usize>, scope_edges, direct_nodes, keep, max_width) -> Result<Canvas, Oversize>`

1. `items`: direct nodes of the scope first (node-index order), then kept
   child groups (group-index order) (:2036-2043).
2. Empty items → `Ok(Canvas::new(1, 1))` (a single blank cell) (:2045).
3. Build a synthesized node list: `Item::Node` → clone label/shape, extra
   `Plain`; `Item::Group(gi)` → RECURSE `build_scope(graph, Some(gi), ...,
   None)` — note inner scopes pass `max_width = None`, so only the outermost
   canvas gets the width check (each nested `layout_canvas` still enforces
   MAX_CANVAS_CELLS) — synthesized node label = group label, shape Rect,
   extra `Frame(sub)` (:2052-2071). `index_of: HashMap<Item, usize>` maps
   items to synth indices.
4. Edges: for the scope's `(f, t, ei)` list in order, skip if either item is
   absent from `index_of`; otherwise clone `label`, `head_to`, `head_from`,
   `line` from `graph.edges[ei]` with remapped endpoints (:2073-2089).
5. Synth `Graph` has empty `index`/`groups`/`node_group`, `cur_group: None`,
   `over_cap: false`, and the parent graph's `dir` (:2091-2100). Calls
   `layout_canvas(&synth, &extras, max_width)`.

## draw_class_box — mermaid.rs:2104

`fn draw_class_box(canvas, p: &Placed, sections: &[Vec<String>])`

Draws the outer box via `draw_box(canvas, p, &[], Shape::Rect)`. `inner =
p.w.saturating_sub(4).max(1)`. Starting at `row = p.y + 1`, for each
NON-EMPTY section (empty sections skipped entirely, no separator): if it is
not the first non-empty section, draw a separator row at `row` — `├` at
`p.x`, `─` fill for `x in p.x+1 .. p.x+p.w-1`, `┤` at `p.x+p.w-1`, all via
`set` with `Cls::Border` — and `row += 1`. Then each line: `text =
fit_label(line, inner)`; x position: section index 0 (title) is centered
`p.x + 1 + PAD + (inner - text.width()).sat / 2`, other sections are
left-aligned at `p.x + 1 + PAD`; drawn with `draw_seq_text(..., Cls::Text)`
(which zeroes mask under the text). `row += 1` per line. Note centering
tests `si == 0` (the literal section index), not "first non-empty".

## draw_frame — mermaid.rs:2135

`fn draw_frame(canvas, p: &Placed, title: &str, sub: &Canvas)`

Draws a Rect box; writes `" {fit_label(title, p.w-4)} "` (space-padded) at
`(p.x + 1, p.y)` via `draw_seq_text` with `Cls::Text` — this overwrites the
TOP BORDER row (mask zeroed under it, so `finalize_mask` won't redraw).
Blits `sub` at `ox = p.x + 1 + (p.w - 2 - sub.w)/2`, `oy = p.y + 1 +
(p.h - 2 - sub.h)/2` (floor division → bias toward top-left).

## bus_spans_td — mermaid.rs:2144

`fn bus_spans_td(graph, ranks, centers, r, exact) -> Vec<(usize,usize,usize,usize,usize)>`

Selects edges (in edge order) with `from != to`, `ranks[from] == r`,
`ranks[to] == r + 1`, and a jog: `exact` → `centers[from] != centers[to]`;
else → `abs_diff(centers) > 1` (TD snaps 1-cell jogs straight, so they need
no bus). Yields `(min(cf,ct), max(cf,ct), from, to, edge_index)`.

## lane_spans — mermaid.rs:2171

Edges with `from != to` and `ranks[to] != ranks[from] + 1` (backward,
same-rank, or forward skipping ranks). Span endpoints are min/max of the
placed centers: `cy` if `vertical` else `cx`. Yields
`(a, b, from, to, edge_index)` in edge order.

## place_td — mermaid.rs:2194

`fn place_td(ranks, max_rank, by_rank, sizes, graph, placed) -> RoutePlan`

1. `centers = assign_positions(by_rank, &sizes.lay_w, GAP_X=3, edges,
   ranks)` — x-centers.
2. Buses (:2204-2216): for `r in 0..max_rank` (last rank excluded),
   `spans = bus_spans_td(..., exact=false)`; if non-empty,
   `assign_tracks(&spans)` → `edge_bus[edge_idx] = slot`, `bus_tracks[r] =
   count`.
3. `rank_h[r]` = max over the rank's nodes of `box_h + extra_h`, default 3
   for an empty rank (unreachable in practice — longest-path ranks have no
   gaps). `rank_y[0] = 0`; `rank_y[r] = rank_y[r-1] + rank_h[r-1] + gap`
   where `gap = GAP_Y.max(bus_tracks[r-1] + 1)` (GAP_Y = 2).
   `canvas_h = rank_y[max] + rank_h[max]`. `band_end[r] = rank_y[r] +
   rank_h[r]` (first row BELOW the rank band; bus slot 0 sits on this row).
4. Placement (:2235-2257): for each rank r, each node in `by_rank[r]` order:
   `x = cx.saturating_sub(w/2)`; `y = rank_y[r] + (rank_h[r] - h -
   extra_h)/2` (floor); `Placed{ x, y, w, h, cx, cy: y + h/2, rank: r }`.
   `diagram_w = max(1, x + w, …)`; nodes with a labeled self-loop also push
   `x + w + 2 + self_label_w`.
5. `content_w` (:2259-2272): starts at `diagram_w`; for every non-self edge
   with a label (`lw = label.width().min(28)`): forward-adjacent →
   `max(content_w, placed[to].cx + 2 + lw)`; otherwise →
   `max(content_w, diagram_w + lw + 1)`.
6. Lanes (:2274-2284): `lane_spans(..., vertical=true)`. Empty →
   `(canvas_w, lane_base) = (content_w, 0)`; else `assign_tracks` fills
   `edge_lane`, `canvas_w = content_w + 1 + count`,
   `lane_base = content_w + 1`.

## place_lr — mermaid.rs:2295

1. `col_w[r]` = max `box_w` in the rank (`unwrap_or(0)`).
2. `max_label` (:2308-2314) = max label width (min 28) over edges that are
   SELF-loops or forward-adjacent; `base_gap = (GAP_X + 1).max(max_label +
   3)` = `4.max(...)`.
3. `centers = assign_positions(by_rank, &sizes.lay_h, sep=1, edges, ranks)`
   — y-centers, 1-row separation.
4. Buses per rank use `bus_spans_td(..., exact=true)` (LR has no jog
   snapping, so any center difference needs a bus).
5. `rank_x[r] = rank_x[r-1] + col_w[r-1] + base_gap.max(bus_tracks[r-1]+1)`.
   `canvas_w = rank_x[max] + col_w[max] + max(2 + self_label_w over
   last-rank nodes with a labeled self-loop, default 0)`.
   `band_end[r] = rank_x[r] + col_w[r]` (first column right of the rank).
6. Placement (:2348-2367): `x = rank_x[r]`; `y = cy.saturating_sub((h +
   extra_h)/2)`; `Placed{ x, y, w, h, cx: x + w/2, cy: y + h/2, rank: r }`
   — note the stored `cy` is recomputed from y and can differ from the
   assign_positions center by rounding/extra_h. `diagram_h = max(1, y + h +
   extra_h)`.
7. Lanes (:2369-2379): `lane_spans(..., vertical=false)` (cx spans). Empty →
   `(canvas_h, lane_base) = (diagram_h, 0)`; else `canvas_h = diagram_h + 1
   + count`, `lane_base = diagram_h + 1`.

## RoutePlan — mermaid.rs:2390

`{ canvas: (w, h), band_end: Vec<usize>, edge_bus: Vec<usize> (per edge),
lane_base: usize, edge_lane: Vec<usize> (per edge) }`.

## assign_tracks — mermaid.rs:2398

`fn assign_tracks(spans: &[(s, e, from, to, edge_idx)]) -> (Vec<(edge_idx, slot)>, usize)`

Copies spans and `sort_unstable()`s them (full 5-tuple lexicographic order:
by start, then end, then from, then to, then edge index — the edge index
makes every tuple unique, so the unstable sort is deterministic). Greedy
first-fit: for each span in sorted order, take the FIRST existing track
whose every member `(s2, e2, f2, t2)` satisfies
`e2 + 2 <= s || e + 2 <= s2 || f2 == f || t2 == t` (separated by a gap of
at least 2 between end and start — i.e. one clear cell — OR sharing the
same source node OR the same target node, because merging buses may
overlap); if none, append a new track. Returns `(edge_idx, slot)` pairs in
sorted-span order plus the track count.

## order_ranks — mermaid.rs:2426 (crossing minimization)

`fn order_ranks(by_rank: &mut [Vec<usize>], edges: &[Edge], ranks: &[usize])`

No-op if `by_rank.len() < 2 || n < 3` (n = node count = `ranks.len()`).
Builds `parents`/`children` adjacency from edges with `from != to` and
`ranks[to] > ranks[from]` (ANY forward edge, not just adjacent), in edge
order, KEEPING duplicates (parallel edges weight the barycenter). `pos[v]`
= index of v within its rank row, initialized from the incoming `by_rank`.
`best = by_rank.clone()`; `best_crossings = count_crossings(...)`; return
immediately if already 0.

Exactly 8 iterations `it in 0..8` (:2456):
- even `it`: downward sweep — for each row from rank 1 upward in order,
  `sort_by_barycenter(row, &parents, &pos)` then immediately refresh `pos`
  for that row (later rows in the same sweep see updated positions).
- odd `it`: upward sweep — for each row from rank `last-1` DOWN to 0,
  `sort_by_barycenter(row, &children, &pos)`, refreshing `pos` per row.

After each iteration, `count_crossings` with the current `pos`; strictly
smaller than best → snapshot `best = by_rank.clone()`. Break out early when
`best_crossings == 0`. Finally copy `best` back into `by_rank` row by row.
Note: comparisons are strict (`<`), so an equal-crossing later ordering does
NOT replace the earlier snapshot.

## sort_by_barycenter — mermaid.rs:2488

Key per node v: `pos[v] as f64` if `neigh[v]` is empty, else
`sum(pos[u] as f64) / len` (sum in adjacency insertion order = edge order;
duplicates counted). Sorted with Rust's `sort_by` using `f64::total_cmp` —
`sort_by` is STABLE, so TIES KEEP THE CURRENT ROW ORDER. The Go port MUST
use a stable sort (`sort.SliceStable`). Keys are always finite here, so
`total_cmp` behaves like `<` except for the theoretical `-0.0 < +0.0`
ordering (total_cmp distinguishes them; a plain `<` comparator with stable
sort would treat them as equal — see risks). Result is written back into
the same row slice positionally.

## count_crossings — mermaid.rs:2506

Collects forward-ADJACENT edges only (`from != to`,
`ranks[to] == ranks[from] + 1`) as `(rank_from, pos_from, pos_to)` in edge
order, then O(m²) pairwise count: a pair on the same `rank_from` crosses iff
`(a.1 < b.1 && a.2 > b.2) || (a.1 > b.1 && a.2 < b.2)` (strict — shared
endpoints never count). Parallel duplicate edges are all counted pairwise.

## assign_positions — mermaid.rs:2527 (f64 coordinate relaxation)

`fn assign_positions(by_rank, size: &[usize], sep: usize, edges, ranks) -> Vec<usize>`

`parents`/`children` built the same way as `order_ranks` (any forward edge,
duplicates kept, edge order). Initial positions per row (in `by_rank` row
order): running `x: f64 = 0`; per node `half = size/2.0`; `x += half; pos =
x; x += half + sep` — first center at `size/2`, packed with `sep`.

Exactly 10 iterations `it in 0..10` (:2555):
- even: for each row TOP-DOWN, `relax_rank(row, &parents, ...)`.
- odd: for each row BOTTOM-UP (`.rev()`), `relax_rank(row, &children, ...)`.

Then `min_left = min over all v of pos[v] - size[v]/2.0` (fold from
`f64::INFINITY`; replaced by 0.0 if not finite). Output per node:
`(pos[v] - min_left).round().max(0.0) as usize`. Rust `f64::round` rounds
HALF AWAY FROM ZERO (Go `math.Round` matches). All f64 ops must be executed
in this exact order for bit-identical output.

## relax_rank — mermaid.rs:2576

`fn relax_rank(nodes: &[usize], neigh, pos: &mut [f64], size, sep)`

Return if the row is empty. `desired[i]` = `pos[v]` if no neighbours else
mean of neighbour positions (sum in adjacency order, then divide by count).
`half(i) = size[nodes[i]] as f64 / 2.0`. Three passes, exactly:

1. Left-to-right: `left[0] = desired[0]`; `left[i] = desired[i].max(
   left[i-1] + half(i-1) + sep + half(i))`.
2. Right-to-left: `right[n-1] = desired[n-1]`; `right[i] = desired[i].min(
   right[i+1] - half(i+1) - sep - half(i))`.
3. `pos[nodes[i]] = (left[i] + right[i]) / 2.0` for all i, THEN a final
   forward clamp: for `i in 1..n`, `min_p = pos[prev] + half(i-1) + sep +
   half(i)`; if `pos[i] < min_p` set it to `min_p`.

The averaging step can transiently violate separation; only the final clamp
guarantees order/separation. Reproduce pass order exactly.

## wrap_label — mermaid.rs:2620

`fn wrap_label(label: &str, width: usize, max_lines: usize) -> Vec<String>`

`width = width.max(1)`. `char_w(c) = char_width(c).max(1)` — zero-width
chars count as 1 HERE, but word-level width `ww = word.width()`
(unicode-width str width) counts them as 0; the two disagree deliberately.
Words come from `label.split_whitespace()` (Unicode White_Space split,
empties dropped — Go `strings.Fields` matches).

Per word:
- `ww > width` (over-wide word): flush `cur` if non-empty; then char-by-char
  chunking: for each char, if `chunk_w + cw > width && !chunk.is_empty()`:
  `carry` = the substring AFTER the LAST occurrence of any of
  `LABEL_BREAK_CHARS` (`_ - . /`) in the chunk (byte `rfind`; the break char
  itself stays on the flushed line; all break chars are 1-byte ASCII), or
  empty if none; push chunk (minus carry) to `lines`; `chunk = carry`,
  `chunk_w = sum of char_w over carry`. Then append the char and add `cw`.
  After the word, `cur = chunk`, `cur_w = chunk_w` (the tail joins
  subsequent words on the same line subject to the normal fit checks).
- word fits, `cur` empty: `cur = word`, `cur_w = ww`.
- `cur_w + 1 + ww <= width`: append `' '` + word; `cur_w += 1 + ww`.
- else: flush `cur` to lines; `cur = word`; `cur_w = ww`.

Trailing `cur` flushed if non-empty. Empty result → single `""` line. If
`lines.len() > max_lines`: truncate to `max_lines` and rebuild the last
line: `target = width.saturating_sub(1).max(1)`; take chars while
`sw + cw <= target` (cw = `char_w`, i.e. min 1); append `…` (U+2026).

## fit_label — mermaid.rs:2692

If `label.width() <= inner` return the label unchanged. Otherwise take chars
while `used + cw + 1 <= inner` where `cw = char_width(c)` (NOT max(1) — a
zero-width char costs 0 and always fits), then append `…`. One column is
reserved for the ellipsis so the result width is <= inner — except when
`inner == 0`, where the result is just `…` (width 1 > inner).

## draw_box — mermaid.rs:2710

`fn draw_box(canvas, p: &Placed, lines: &[String], shape: Shape)`

Corners: `Shape::Round | Shape::Diamond` → `╭ ╮ ╰ ╯`;
`Shape::Rect` → `┌ ┐ └ ┘`. NOTE: Diamond has NO special geometry in this
renderer — it draws exactly like Round. Corners are written with `set(...,
Cls::Border)`. Sides are mask-drawn: `add_bits(cx, y, L|R)` and
`add_bits(cx, bottom, L|R)` for interior columns; `add_bits(x, cy, U|D)` and
`add_bits(right, cy, U|D)` for interior rows. QUIRK: since `add_bits` sets
`cls = Edge` when the cell wasn't `Border`, the box SIDES carry
`Cls::Edge` while only the four CORNERS carry `Cls::Border`; sides also
absorb `cur_style` (STY_SOLID at node-draw time). Plain output unaffected;
styled spans reflect this.

Then the whole rect `x..=right × y..=bottom` is marked `occupied`
(:2733-2738) — done AFTER the side add_bits, so those succeed. `inner =
w.saturating_sub(2*PAD + 2).max(1)`. Text: line li at row `y + 1 + li`,
`text = fit_label(line, inner)`, `text_x = x + 1 + PAD +
inner.saturating_sub(text.width()) / 2` (centered, floor). Chars written
with `set(..., Cls::Text)` (mask NOT cleared, unlike draw_seq_text; interior
cells have no mask anyway); wide glyphs write `CONT` in their `cw - 1`
continuation columns; cursor advances by `char_width(c).max(1)`.

## head_glyph — mermaid.rs:2793

`fn head_glyph(head: Head, arrow: char) -> char`: `Circle → 'o'` (ASCII),
`Cross → '×'` (U+00D7), `DiamondFill → '◆'` (U+25C6), `DiamondOpen → '◇'`
(U+25C7), `Triangle` → hollow twin of the arrow param (`▼→▽`, `▲→△`,
`◄→◁`, `▶→▷`, other unchanged), everything else (`None`, `Arrow`) → the
arrow param itself.

## route_forward — mermaid.rs:2760 (TD, forward-adjacent)

`bx = to.cx` if `|from.cx - to.cx| <= 1` (snap small jogs straight) else
`from.cx`. `by = from.y + from.h - 1` (from's bottom border row);
`head_row = to.y - 1`. `junction(bx, by, D)` punches through the border;
`seg_v(bx, by, bus)` (the border cell itself is occupied so add_bits skips
it); if `bx == tx` a single `seg_v(bx, bus, head_row)`, else
`seg_h(bus, bx, tx)` then `seg_v(tx, bus, head_row)`.

Arrowheads: `head_to == None` → `add_bits(tx, head_row, U)` (plain line end,
no bit connecting into the target box); else `set(tx, head_row,
head_glyph(head_to, '▼'), Cls::Edge)`. `head_from != None` → `set(bx, by,
head_glyph(head_from, '▲'), Cls::Edge)` (overwrites the border cell char —
being non-space it survives finalize_mask). Label:
`place_label(canvas, label, head_row, tx + 1)`.

## route_self — mermaid.rs:2810 (self-loop, both TD and LR)

`bottom = p.y + p.h - 1`; `exit_x = p.cx + 1`; `ret_x = p.x + p.w - 2`.
Bail (draw nothing) if `ret_x <= exit_x || bottom + 2 >= canvas.h`. Glyph
set by `edge.line`: Dotted `('╎','╌','╰','╯')`, Thick `('┃','━','┗','┛')`,
Solid `('│','─','╰','╯')` — the loop is drawn with DIRECT `set` calls (not
mask), except `junction(exit_x, bottom, D)` which merges a `┬` into the
bottom border. Cells: `(exit_x, bottom+1) = v`; `(exit_x, bottom+2) = bl`;
`h` fill for `x in exit_x+1 .. ret_x` at row bottom+2; `(ret_x, bottom+2) =
br`; `(ret_x, bottom+1) = head_glyph(edge.head_to, '▲')` — NOTE
`head_to == None` falls to the default arm and still draws `▲`. All these
`set` cells are inside the occupied box footprint? No — they are BELOW the
box (rows bottom+1/+2), in the `extra_h` band. Label:
`place_label(..., row bottom + 1, start p.x + p.w + 1)`.

## route_back — mermaid.rs:2835 (TD, non-adjacent: back/skip/same-rank)

Exits the RIGHT border of `from` at `(sx = from.x + from.w - 1, sy =
from.cy)`, travels to vertical lane `lane_x`, and enters the RIGHT side of
`to` at row `tyc = to.cy`. `junction(sx, sy, R)`; `seg_h(sy, sx, lane_x)`;
`seg_v(lane_x, sy, tyc)`; `seg_h(tyc, tx + 1, lane_x)` where `tx = to.x +
to.w - 1`. Arrow cell is at `(tx + 1, tyc)` — ONE COLUMN RIGHT of the
target border: `head_to == None` → `add_bits(tx+1, tyc, R)`, else `set`
`head_glyph(head_to, '◄')`. `head_from != None` → `set(sx, sy,
head_glyph(head_from, '◄'))`. Label at row `tyc.saturating_sub(1)`, start
`lane_x.saturating_sub(label.width() + 1)` — RAW label width (not capped at
MAX_LABEL) used for the start offset even though place_label fits the text.

## route_forward_lr — mermaid.rs:2865 (LR, forward-adjacent)

`rx = from.x + from.w - 1`, `ry = from.cy`, `ly = to.cy`, `head_col =
to.x - 1`. `junction(rx, ry, R)`; `seg_h(ry, rx, bus)`; if `ry == ly` (no
snapping — exact equality only) `seg_h(ry, bus, head_col)`, else
`seg_v(bus, ry, ly)` then `seg_h(ly, bus, head_col)`. Arrowheads: `None` →
`add_bits(head_col, ly, R)`, else `set(head_col, ly, head_glyph(head_to,
'▶'))`; `head_from != None` → `set(rx, ry, head_glyph(head_from, '◄'))`.
Label at row `ly.saturating_sub(1)`, start `bus + 1`.

## route_back_lr — mermaid.rs:2894 (LR, non-adjacent)

Exits the BOTTOM border of `from` at `(sx = from.cx, sy = from.y + from.h -
1)`, travels down to horizontal lane `lane_y`, across to `tx = to.cx`, and
up into the bottom of `to` (`ty = to.y + to.h - 1`). `junction(sx, sy, D)`;
`seg_v(sx, sy, lane_y)`; `seg_h(lane_y, sx, tx)`; `seg_v(tx, lane_y, ty +
1)`. Arrow at `(tx, ty + 1)`: `None` → `add_bits(..., D)`, else glyph
`head_glyph(head_to, '▲')`; `head_from != None` → `set(sx, sy,
head_glyph(head_from, '▲'))`. Label at row `lane_y.saturating_sub(1)`,
start `(sx + tx) / 2`.

## place_label — mermaid.rs:2919

Return if `row >= canvas.h`. `text = fit_label(label, MAX_LABEL=28)`.
Starting at `start_x`, per char: `cw = char_width(c).max(1)`; STOP (break,
truncating the rest) if `x + cw > canvas.w`, or if ANY of the cw cells is
blocked (`ch != ' ' || mask != 0 || occupied`). Otherwise `set` the char
with `Cls::EdgeLabel` plus `CONT` continuations, advance by cw. Labels are
silently truncated at the first obstruction — partial labels are expected
output.

## compute_ranks — mermaid.rs:2945

Builds `children` adjacency and in-degrees from NON-SELF edges in edge order
(duplicates kept). DFS coloring (0 white / 1 gray / 2 black) builds a
cycle-broken DAG plus a postorder: roots = nodes with indeg 0 in index
order; DFS starts iterate `roots` first, then ALL nodes `0..n` (so
cycle-only components start from their lowest node index). Ranks are
longest-path: iterate `order` in REVERSE (reverse postorder = topological
order) and for each dag child `v` of `u`: `rank[v] = rank[v].max(rank[u] +
1)`. All nodes start at rank 0; every rank value 0..=max is occupied.

## dfs_dag — mermaid.rs:2976

Iterative DFS with an explicit `(node, child_cursor)` stack; `color[start] =
1` on push. Loop on the top frame: if children remain, take
`children[u][cursor]`, advance cursor; if `color[v] == 1` (gray = on the
current stack) the edge is a BACK EDGE and is DROPPED (cycle break) — note
edges to BLACK nodes (forward/cross edges) ARE kept in `dag[u]`; duplicate
parallel edges to a black node are pushed multiple times (harmless for the
max-relaxation). If `color[v] == 0`, mark gray and push. When a frame's
children are exhausted: `color[u] = 2`, append u to `order` (postorder),
pop.

Determinism: everything is driven by node index order and edge insertion
order; child visit order is `children[u]` insertion order (edge order).

## Cross-cutting determinism / port notes

- No HashMap/HashSet ITERATION occurs anywhere in this section (only
  get/insert/entry), so Rust hash order never leaks into output. The Go
  port must likewise never range over maps where order matters.
- `sort_by_barycenter` relies on Rust's STABLE `sort_by` for tie-breaking;
  Go must use `sort.SliceStable` with a `<` comparator on float64 keys
  (see risks for the -0.0 caveat of `total_cmp`).
- `assign_tracks` uses `sort_unstable` but on unique 5-tuples → any
  correct lexicographic sort reproduces it.
- All integer division is floor (usize); `saturating_sub` clamps at 0 —
  Go needs explicit max(a-b, 0) helpers.
- f64 math in `assign_positions`/`relax_rank`/`sort_by_barycenter` must run
  in the exact documented operation order; final conversion is
  round-half-away-from-zero (`math.Round`) then clamp at 0 then truncate to
  integer.
