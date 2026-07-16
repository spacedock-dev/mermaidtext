# Upstream inventory: sequence diagrams + fallback (mermaid.rs:3006-3633)

Source: `/Users/clkao/git/spacedock-research/mermaidtext/upstream/mermaid.rs` (xai-org/grok-build @ b189869).
This section covers the sequence-diagram parser/layout and the framed-source fallback renderer.

Cross-referenced items defined elsewhere (documented in other inventory files, cited here
only where their exact behavior affects this section):
`PAD = 1` (mermaid.rs:30), `WRAP_WIDTH = 24` (:35), `CONT = '\u{0}'` (:43),
`MAX_NODES = 128` (:44), `MAX_EDGES = 512` (:45), `MAX_CANVAS_CELLS = 1 << 21` (:48),
`char_width` (:50, `UnicodeWidthChar::width(c).unwrap_or(0)`), `Oversize { Width, Cells }` (:55),
`split_statements` (:278), `clean_label` (:471), `decode_html_entities` (:497),
`non_empty` (:733), mask bits `U=1 D=2 L=4 R=8` (:1383-1386), `Canvas` (:1401),
`fit_label` (:2692), `draw_box` (:2710), `Placed` (:1719), `Shape::Rect` (:96),
`.width()` on strings = `UnicodeWidthStr::width` (unicode-width crate).

## Constants

### SEQ_GAP (mermaid.rs:3006)
`const SEQ_GAP: usize = 5;` — minimum horizontal gap between adjacent participant lifelines.

### SEQ_OPS (mermaid.rs:3007-3016)
`&[(&str, bool, SeqHead)]` — operator table, tried IN THIS EXACT ORDER at each scan
position (order matters: longer/more specific ops shadow prefixes):

| index | op string | dashed | head |
|---|---|---|---|
| 0 | `-->>` | true  | Arrow |
| 1 | `->>`  | false | Arrow |
| 2 | `--x`  | true  | Cross |
| 3 | `-x`   | false | Cross |
| 4 | `--)`  | true  | Arrow |
| 5 | `-)`   | false | Arrow |
| 6 | `-->`  | true  | Arrow |
| 7 | `->`   | false | Arrow |

Async ops `--)`/`-)` render identically to `-->>`/`->>` (both `SeqHead::Arrow`).
There is no bidirectional (`<<->>`) support; such input matches `->>` at the first `-`
whose suffix starts with `->>`, folding the `<<` into the from-id.

### TOO_WIDE_HINT (mermaid.rs:3503-3504)
Exact string (note U+2014 EM DASH, no trailing newline):
`This diagram is too wide to display here — open the image to view it in full.`

## Types

### SeqHead (mermaid.rs:3018-3022)
`enum SeqHead { Arrow, Cross }` — Clone, Copy, PartialEq. Arrowhead style of a message.

### NoteAnchor (mermaid.rs:3024-3028)
```
enum NoteAnchor { Over(usize, usize), Left(usize), Right(usize) }
```
Participant indices. `Over(l, r)` is always stored normalized with `l <= r`
(min/max applied at parse, mermaid.rs:3200). Single-participant `note over A` stores
`Over(a, a)`.

### SeqItem (mermaid.rs:3030-3045)
```
enum SeqItem {
    Message { from: usize, to: usize, text: Option<String>, dashed: bool, head: SeqHead },
    Note    { anchor: NoteAnchor, text: String },
    Divider { text: String },
}
```
`Divider` is how `loop`/`alt`/`else`/`end` etc. are rendered: a full-width horizontal
rule with the raw statement text as label (no actual frames/nesting).

### Sequence (mermaid.rs:3047-3051)
```
struct Sequence { labels: Vec<String>, index: HashMap<String, usize>, items: Vec<SeqItem> }
```
`labels[i]` is the display label of participant `i`; `index` maps participant id string
to index. Participant order = first-mention order (declaration or first use in a
message/note). Iteration in layout is always over `labels`/`items` by index, so the
HashMap never affects output order.

### Sequence::participant (mermaid.rs:3054-3067)
`fn participant(&mut self, id: &str, label: Option<&str>) -> Option<usize>`
- If `id` already registered: if `label` is `Some`, OVERWRITE `labels[i]` with it
  (a later `participant X as Y` re-labels an already-seen X); return existing index.
- Else if `labels.len() >= MAX_NODES` (128): return `None` (whole parse fails → fallback).
- Else insert `id -> len`, push `label.unwrap_or(id).to_string()`, return new index.

## parse_sequence (mermaid.rs:3070-3177)

`fn parse_sequence(src: &str) -> Option<Sequence>` — `None` triggers the raw-source fallback.

Statement extraction (3071-3074): every source line is run through `split_statements`
(mermaid.rs:278): splits on `;` outside double quotes, truncates the line at `%%`
(comment) outside quotes, trims each piece, drops empties. So multiple statements per
line are allowed and blank/comment lines vanish.

Header (3075-3082): the FIRST statement's first whitespace token must equal
`sequencediagram` case-insensitively, else `None`. Anything after that token in the
header statement is silently ignored. No statements at all → `None` (via `first()?`).

State (3089-3091): `autonumber: bool` flag, `msg_count: usize`, and
`blocks: Vec<bool>` — a stack where `true` = labeled block (loop/alt/...) and
`false` = unlabeled (`rect`/`box`).

For each statement after the header, dispatch on the first whitespace token
lowercased (3093-3095):

- `participant` | `actor` (3096-3106): `rest = st[first.len()..].trim()`; empty rest →
  `None` (hard failure). `rest.split_once(" as ")` — FIRST occurrence, case-sensitive,
  spaces required — yields `(id.trim(), Some(clean_label(label)))`; otherwise the whole
  rest is the id with no label. `clean_label` strips HTML tags, one layer of `"..."` or
  `'...'` quotes, backtick-markdown, and decodes HTML entities. Registration failure
  (MAX_NODES) → `None`. An id itself cannot contain ` as ` (first split wins), but a
  quoted label may (split is on the first occurrence after the id).
- `autonumber` (3107): sets flag true. No `autonumber off` support — the token after
  `autonumber` is ignored, so `autonumber off` still ENABLES numbering.
- `activate` | `deactivate` | `create` | `destroy` | `title` | `acctitle` | `accdescr`
  | `links` | `link` | `properties` (3108-3109): complete no-ops. Notably
  `create participant D` does NOT register D; D only exists once used in a
  message/note. No activation bars are ever drawn.
- `note` (3110-3120): `parse_note_anchor(rest)?` — failure (bad anchor keyword or
  missing `:`) fails the whole parse. If `seq.items.len() >= MAX_EDGES` (512) → `None`.
  Pushes `SeqItem::Note`.
- `loop` | `alt` | `opt` | `par` | `critical` | `break` | `else` | `and` | `option`
  (3121-3138): for `else`/`and`/`option`, if the innermost open block is not labeled
  (`blocks.last() != Some(&true)`) the statement is SKIPPED (`continue`) — this covers
  both "no open block" and "inside rect/box". Otherwise (`loop`.. openers) push `true`
  onto `blocks`. Then MAX_EDGES check → `None`, and push
  `Divider { text: decode_html_entities(st) }` — the FULL statement text including the
  keyword (e.g. `alt is sick`). `else`/`and`/`option` inside a labeled block emit a
  divider WITHOUT pushing to `blocks`.
- `rect` | `box` (3139): push `false` onto `blocks`; no divider emitted.
- `end` (3140-3149): pop `blocks`. Only if the popped value was `true` (labeled block):
  MAX_EDGES check → `None`, push `Divider { text: "end" }`. `end` with empty stack or
  closing a rect/box emits nothing.
- anything else (3150-3169): `parse_seq_message(st)?` — failure fails the whole parse
  (this is the main rejection path for unsupported syntax). If autonumber:
  `msg_count += 1` and text becomes `format!("{msg_count}. {text}")`, or
  `format!("{msg_count}.")` when the message had no text (note: no trailing space in
  the no-text case). MAX_EDGES check → `None`. Push `SeqItem::Message`.

Final (3173-3176): `None` if no participants were ever registered, else `Some(seq)`.
A diagram with participants but zero items is valid (renders just the two box rows and
lifelines).

Summary of what makes parse_sequence return None (→ fallback, not-too-wide flavor):
no statements; header token ≠ `sequencediagram`; `participant`/`actor` with empty rest;
more than 128 participants; more than 512 items; malformed `note` (unknown anchor or no
`:`); any other statement that fails `parse_seq_message` (no operator found, empty
from-id, empty to-id).

## parse_note_anchor (mermaid.rs:3179-3206)

`fn parse_note_anchor(rest: &str, seq: &mut Sequence) -> Option<(String, NoteAnchor)>`

- Lowercases `rest` (ASCII), then strips one of these prefixes IN ORDER:
  `"over "` (kind 0), `"left of "` (kind 1), `"right of "` (kind 2). No match → `None`.
  Slices the ORIGINAL string by byte length (`&rest[rest.len() - r.len()..]`) so id case
  is preserved (safe: ASCII lowercase preserves byte length).
- `split_once(':')` on the remainder → `(ids, text)`; no colon → `None`.
- `text = decode_html_entities(text.trim())` (may be empty string; notes keep empty text).
- `ids.split(',')`, each trimmed, empties filtered. First id is registered
  (`participant(id, None)?`).
- kind 0 (`over`): optional second id (registered too); missing → same as first.
  Anchor is `Over(a.min(b), a.max(b))`. A THIRD id and beyond is silently ignored.
- kind 1 → `Left(a)`, kind 2 → `Right(a)`; extra comma ids ignored.
- Participant registration failure (MAX_NODES) propagates `None`.

## parse_seq_message (mermaid.rs:3208-3242)

`fn parse_seq_message(st, seq) -> Option<(usize, usize, Option<String>, bool, SeqHead)>`

- Operator search (3212-3224): iterate `st.char_indices()` left to right; at each char
  boundary, try SEQ_OPS in table order; the FIRST position with any match wins, and at
  that position the FIRST table entry that matches wins. Consequence: `-->>` beats
  `-->`; a `-` inside an id that doesn't start an op is skipped. No op anywhere → `None`.
- `from_id = st[..pos].trim()`; empty → `None`.
- After the op: `trim_start()` then `trim_start_matches(['+', '-'])` — strips ALL
  leading `+`/`-` characters (activate/deactivate shorthand), repeated ones included.
- `split_once(':')`: to-id is the left part trimmed; message text is
  `non_empty(decode_html_entities(text.trim()))` (`non_empty` maps `""` → `None`).
  Without a colon: whole rest is the to-id and text is `None`.
- `to_id` empty → `None`. Both participants registered with `participant(id, None)?`
  (auto-creates, label = id).

## note_geometry (mermaid.rs:3244-3257)

`fn note_geometry(xs: &[usize], anchor: &NoteAnchor, text_w: usize) -> (usize, usize)`
returns `(x, w)` — left column and total width of the 3-row note box.
With `PAD = 1`, `text_w + 2*PAD + 2 = text_w + 4`.

- `Over(l, r)` (3246-3250): `center = (xs[l] + xs[r]) / 2` (floor);
  `w = max(xs[r] - xs[l] + 5, text_w + 4)`; `x = center.saturating_sub(w / 2)` (floor).
- `Left(i)` (3251-3254): `w = text_w + 4`; `x = xs[i].saturating_sub(2 + w - 1)`
  = `xs[i] - w - 1` saturating; box right border lands at `xs[i] - 2`, leaving a 1-cell
  gap before the lifeline (unless saturation clamps x to 0 and squashes it against the
  left edge).
- `Right(i)` (3255): `x = xs[i] + 2`, `w = text_w + 4` (1-cell gap after the lifeline).

## layout_sequence (mermaid.rs:3259-3486)

`fn layout_sequence(&Sequence, &MermaidStyles, Option<usize>) -> Result<MermaidArt, Oversize>`

### Participant boxes (3264-3274)
- `labels[i] = fit_label(seq.labels[i], WRAP_WIDTH=24)` — single line, truncated with a
  trailing `…` if wider than 24 (fit_label reserves 1 col for the ellipsis).
- `box_w[i] = labels[i].width().max(1) + 2*PAD + 2` = width+4 (min 5).
- `box_h = 3` always.

### Column positions (3276-3327)
- Initial gaps between adjacent lifelines (3278-3280):
  `gaps[i] = max(SEQ_GAP=5, ceil(box_w[i]/2) + ceil(box_w[i+1]/2) + 1)`
  (`div_ceil`), for i in `0..n-1`.
- Width requirements `reqs: Vec<(l, r, need)>` collected in ITEM ORDER (3282-3314):
  - Message `from != to`: `(min, max, max(text_w + 2, 4))` where `text_w` is the
    UnicodeWidthStr width of the text or 0 if none.
  - Self-message (`from == to`) only if `from + 1 < n`:
    `(from, from+1, 5 + text_w + 2)` i.e. `text_w + 7`. A self-message on the LAST
    participant produces no req (handled by canvas widening instead).
  - Note `Over(l, r)` with `l < r`: `(l, r, text_w.saturating_sub(1))` — note the −1.
  - Note `Over(i, i)`: `half = (text_w + 4).div_ceil(2) + 2`; push `(i-1, i, half)` if
    `i > 0` AND push `(i, i+1, half)` if `i + 1 < n` (both, when both exist).
  - Note `Left(i)` with `i > 0`: `(i-1, i, text_w + 7)`.
  - Note `Right(i)` with `i + 1 < n`: `(i, i+1, text_w + 7)`.
  - `Left(0)`, `Right(last)`, dividers: no req.
- Resolution (3315-3321): `reqs.sort_by_key(|(l, r, _)| r - l)` — STABLE sort by span
  width ascending, ties keep item order. For each req: `cur = sum(gaps[l..r])`; if
  `cur < need`, add the deficit to `gaps[r - 1]` ONLY (the rightmost gap in the span).
  Determinism-critical: Go's `sort.Slice` is NOT stable — use `sort.SliceStable` or
  equivalent.
- Positions (3323-3327): `xs[0] = box_w[0] / 2` (floor); `xs[i] = xs[i-1] + gaps[i-1]`.

### Canvas width (3329-3344)
`canvas_w = xs[n-1] + ceil(box_w[n-1]/2) + 1`, then max'ed with, per item:
- self-message: `xs[from] + 5 + text_w + 1`;
- note: `x + w + 1` from `note_geometry`;
- divider: `text.width() + 4`.
(Regular messages don't widen the canvas.)

### Rows (3346-3365)
`y` starts at `box_h + 1 = 4`. Each item is assigned row `rows[k] = y`, then y advances:
- Message: self → 4; with text → 3; without text → 2.
- Note → 4. Divider → 2.
`bottom_top = y` after all items; `canvas_h = bottom_top + box_h`.
(So one blank row always separates the last item from the bottom boxes, because each
advance includes trailing spacing; a diagram with no items has `bottom_top = 4`,
leaving one blank row between the box rows at y=0..2 and y=4..6.)

### Oversize checks (3367-3374) — ORDER MATTERS
1. If `max_width` is Some and `canvas_w > max_width` → `Err(Oversize::Width)`.
2. If `canvas_w * canvas_h > MAX_CANVAS_CELLS` (2^21, saturating mul) → `Err(Oversize::Cells)`.

### Drawing order (3376-3480) — every step affects final bytes
1. Participant boxes (3377-3395): for each i, at `y = 0` AND `y = bottom_top`
   (top row first inside the per-participant loop), `Placed { x: xs[i] - box_w[i]/2
   (saturating), w: box_w[i], h: 3, cx: xs[i], cy: y+1, rank: 0 }`, drawn with
   `draw_box(..., [labels[i]], Shape::Rect)` (sharp corners `┌┐└┘`; label centered;
   box footprint marked `occupied`).
2. Note boxes (3396-3410): drawn NOW (before lifelines) via `draw_box` with
   `Shape::Rect`, `h = 3`, geometry from `note_geometry(xs, anchor, text.width())`.
   Because draw_box marks cells occupied, the lifeline `seg_v` below will SKIP every
   cell covered by a note box (lifelines pass "behind" notes).
3. Lifelines (3411-3415): for each x in `xs`: `junction(x, box_h-1 = 2, D)`,
   `seg_v(x, 3, bottom_top - 1)`, `junction(x, bottom_top, U)`. `junction` bypasses the
   occupied check and ORs into the mask, so the participant box borders acquire a
   `┬` (top box bottom border, mask L|R|D) and `┴` (bottom box top border, mask L|R|U)
   at the lifeline column when `finalize_mask` runs. `seg_v` uses `add_bits` (skips
   occupied cells, i.e. note-box interiors).
4. Items (3417-3478), in item order, at their assigned row r:
   - Message (3419-3467): `line_ch = '╌'` (U+254C) if dashed else `'─'`.
     - Self-message (3427-3444): `x = xs[from]`. `junction(x, r, R)` (merges into the
       lifeline mask → `├` after finalize). `set(x+1, r, line_ch)`, `set(x+2, r,
       line_ch)`, `set(x+3, r, '╮')`, `set(x+3, r+1, '│')`, `set(x+1, r+2, '×' if
       Cross else '◄')`, `set(x+2, r+2, line_ch)`, `set(x+3, r+2, '╯')`. Text (if any)
       via `draw_seq_text` at `(x+5, r+1)` with `Cls::Text` — NOT width-limited.
     - Normal message (3445-3466): `x0 = xs[from]`, `x1 = xs[to]`,
       `rightward = x1 > x0`, `arrow_row = r+1` if text present else `r`,
       `(lo, hi) = (min, max)`. `junction(x0, arrow_row, R if rightward else L)`
       (→ `├`/`┤` on the from-lifeline). Line chars `set(x, arrow_row, line_ch)` for
       `x in lo+1..hi` (overwrites intermediate lifelines unconditionally). Head char:
       Cross → `×`; Arrow rightward → `▶`; Arrow leftward → `◄`; placed at
       `x1 - 1` (rightward) or `x1 + 1` (leftward) — one cell short of the target
       lifeline, overwriting the last line char. The target lifeline cell itself is
       untouched (stays `│`). Text: `t = fit_label(text, span.max(1))` with
       `span = hi - lo - 1`; `tx = lo + 1 + (span - t.width())/2` (saturating sub,
       floor div); drawn with `draw_seq_text` at row `r` (the row ABOVE the arrow),
       clearing the mask so intermediate lifelines are blanked under spaces too.
   - Note (3469): nothing here (already drawn in step 2).
   - Divider (3470-3476): `set(x, r, '─', Cls::Edge)` for EVERY x in `0..canvas_w`
     (visually severs all lifelines on that row — set() writes a real char, so
     finalize_mask leaves it alone; the lifeline mask bits at that row become
     invisible). Label: `t = fit_label(text, canvas_w.saturating_sub(4))`, then
     `draw_seq_text(&format!(" {t} "), x=2, r, Cls::EdgeLabel)` — one space padding
     each side, starting at column 2.
5. `canvas.finalize_mask()` (3480): converts remaining mask bits on SPACE cells into
   box-drawing glyphs (this is what materializes the lifelines `│`, the `┬`/`┴` box
   junctions, and the `├`/`┤` message-origin junctions).
6. `canvas.to_lines(styles)` → `(styled_lines, plain_lines)`; returns `MermaidArt`.

## draw_seq_text (mermaid.rs:3488-3501)

`fn draw_seq_text(canvas: &mut Canvas, text: &str, x: usize, y: usize, cls: Cls)`
For each char c: `cw = char_width(c).max(1)` (zero-width chars occupy 1 cell here).
For `k in 0..cw`: if `(x+k, y)` in bounds, ZERO the mask at that cell (so a space in
the text truly blanks any lifeline/edge bits under it — finalize_mask would otherwise
re-materialize a `│` under a space), then `set(cur+k, y, c if k==0 else CONT, cls)`.
`CONT` (`'\u{0}'`) marks wide-glyph continuation cells so the line builder emits no
stray space. Writes are unconditional overwrites (bounds-checked by `set`).

## fallback (mermaid.rs:3506-3574)

`fn fallback(src: &str, styles: &MermaidStyles, max_width: Option<usize>, too_wide: bool) -> MermaidArt`

Renders the raw mermaid source in a rounded frame. How it is reached (render(),
mermaid.rs:70-92): every parser returning `None` (unsupported diagram type OR invalid
input for a recognized type — indistinguishable) → `too_wide = false`;
`Err(Oversize::Width)` → `too_wide = true`; `Err(Oversize::Cells)` → `too_wide = false`.
So the four reasons collapse to: hint appended only for `Oversize::Width`.

- `header = first_word(src)`; `title = format!(" mermaid: {header} ")` (one leading and
  one trailing space). The title is NEVER truncated, even beyond max_width.
- `limit = max_width.map(|m| m.saturating_sub(4).max(8))` — body lines are chunked to
  at least 8 columns regardless of how small max_width is; `None` max_width = no chunking.
- `body`: `src.lines()`, each `trim_end()`ed (trailing whitespace only), then
  `skip_while(is_empty)` (drops LEADING blank lines only; interior/trailing blanks
  remain as empty strings), then `flat_map(chunk_line(l, limit))`.
- `content_w = max(all body line widths, title.width())` (title always participates,
  so `unwrap_or(0)` is unreachable in practice); `inner = content_w + 2`.
- Top border (plain): `"╭" + title + "─" * (inner - title.width()) + "╮"`
  (saturating repeat count; ≥ 2 dashes since inner ≥ title.width()+2).
  Styled: three spans — `╭` in `styles.border`, title in `styles.title`, dashes+`╮`
  in `styles.border`.
- Each body line (plain): `"│ " + line + " " * pad + " │"` with
  `pad = content_w - line.width()` (saturating). Styled spans: `"│ "` border,
  line in `styles.node_text`, `" "*pad + " │"` border.
- Bottom (plain): `"╰" + "─" * inner + "╯"`. All frame lines are width `inner + 2`
  = `content_w + 4`.
- If `too_wide`: append `wrap_words(TOO_WIDE_HINT, max_width)` lines AFTER the frame,
  each as its own plain line (styled: `styles.border` + ITALIC modifier). Note the hint
  wraps to `max_width` itself, not to `limit`.

## chunk_line (mermaid.rs:3576-3599)

`fn chunk_line(line: &str, limit: Option<usize>) -> Vec<String>`
- `limit == None` → `vec![line]` unchanged. `line.width() <= limit` → `vec![line]`
  (early exit uses UnicodeWidthStr, where zero-width chars count 0).
- Otherwise hard-chunk by chars: `cw = char_width(c).max(1)` (zero-width chars count 1
  DURING chunking — a deliberate mismatch with the early-exit measure); when
  `cur_w + cw > limit && !cur.is_empty()`, flush current chunk and reset. A single char
  wider than limit is still emitted alone. Splits mid-word, never adds hyphens. Final
  partial chunk flushed if non-empty. `chunk_line("", Some(k))` → `vec![""]`.

## wrap_words (mermaid.rs:3601-3625)

`fn wrap_words(text: &str, limit: Option<usize>) -> Vec<String>`
- `None` limit → `vec![text]`.
- Greedy word wrap: words = `text.split(' ')` with empties filtered (only ASCII space,
  not general whitespace). If `cur` is empty take the word unconditionally (even if
  wider than limit); else append `" " + word` iff `cur.width() + 1 + word.width() <=
  limit`; else flush and start a new line with the word.
- Finally every produced line is passed through `chunk_line(l, Some(limit))` — so an
  overlong single word gets hard-split.

## first_word (mermaid.rs:3627-3632)

`fn first_word(src: &str) -> String` — first `split_whitespace` token of the whole
source, or `"diagram"` if the source is all whitespace. Used only for the fallback
frame title (e.g. `flowchart`, `gantt`, `pie`).
