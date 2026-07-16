# Upstream inventory: mermaid.rs lines 1-1382 (module doc, entry point, parsers)

Source: `upstream/mermaid.rs` (xai-org/grok-build @ b189869, Apache-2.0). This section covers
the module doc, the `render()` entry point, all shared constants and core types, and the
parsers for flowchart/graph, stateDiagram, classDiagram, and erDiagram, plus `render_class`.
Layout/canvas code starting at mermaid.rs:1383 (`const U/D/L/R`, `Cls`, `STY_*`) is out of
scope here.

## Module doc and public surface (mermaid.rs:1-27)

- mermaid.rs:1-5 — module doc: self-contained terminal renderer for Mermaid; renders
  `graph`/`flowchart`, `sequenceDiagram`, `stateDiagram` as Unicode box art; unsupported
  types fall back to raw source in a framed box.
- mermaid.rs:14-21 — `MermaidStyles` (`pub(crate)`, `Clone, Copy`): fields `border`,
  `node_text`, `edge`, `edge_label`, `title`, all `ratatui::style::Style`. The Go port
  needs an equivalent style bundle; only the plain-line output must be byte-identical.
- mermaid.rs:23-27 — `MermaidArt` (`pub(crate)`): `styled_lines: Vec<Line<'static>>` and
  `plain_lines: Vec<String>`.

## Constants (mermaid.rs:29-48)

| Constant | Value | Notes |
|---|---|---|
| `MAX_LABEL` | 28 | mermaid.rs:29 |
| `PAD` | 1 | mermaid.rs:30 |
| `GAP_X` | 3 | mermaid.rs:31 |
| `GAP_Y` | 2 | mermaid.rs:32 |
| `WRAP_WIDTH` | 24 | mermaid.rs:35 — labels wrap to at most this many display columns per line |
| `MAX_LINES` | 4 | mermaid.rs:36 — overflow truncated with ellipsis |
| `LABEL_BREAK_CHARS` | `['_', '-', '.', '/']` | mermaid.rs:41 — preferred break points when a single word is too wide; upstream comment says it mirrors `TOKEN_BREAK_CHARS` in a separate renderer and must be kept in sync |
| `CONT` | `'\u{0}'` (NUL) | mermaid.rs:43 — sentinel for the trailing column of a wide glyph; never emitted |
| `MAX_NODES` | 128 | mermaid.rs:44 |
| `MAX_EDGES` | 512 | mermaid.rs:45 |
| `MAX_GROUPS` | 24 | mermaid.rs:46 |
| `MAX_GROUP_DEPTH` | 6 | mermaid.rs:47 |
| `MAX_CANVAS_CELLS` | `1 << 21` = 2,097,152 | mermaid.rs:48 |

## char_width (mermaid.rs:50-52)

`fn char_width(c: char) -> usize` — `UnicodeWidthChar::width(c).unwrap_or(0)`, i.e. the
`unicode-width` crate's per-char display width with control chars (which return `None`)
mapped to 0. Porting risk: Go must reproduce this exact width table (ambiguous-width East
Asian chars are narrow; zero-width joiners etc. are 0). Any divergence changes canvas
geometry everywhere.

## Oversize (mermaid.rs:54-58)

`enum Oversize { Width, Cells }` — error type returned by layout functions.
`Width` = diagram wider than `max_width`; `Cells` = canvas would exceed `MAX_CANVAS_CELLS`.

## render — entry point (mermaid.rs:61-93)

`pub(crate) fn render(src: &str, styles: &MermaidStyles, max_width: Option<usize>) -> Option<MermaidArt>`

1. mermaid.rs:66-68 — if `src.trim()` is empty, return `None` (no art at all).
2. mermaid.rs:70-85 — parse dispatch, strictly in this order, first parser returning
   `Some` wins:
   1. `parse_graph(src)` — if it succeeds: `layout_flowchart` when `graph.groups` is empty,
      `render_grouped` otherwise.
   2. `parse_state(src)` → `layout_flowchart`.
   3. `parse_class(src)` → `render_class(graph, infos, ...)`.
   4. `parse_er(src)` → `render_class(graph, infos, ...)`.
   5. `parse_sequence(src)` → `layout_sequence`.
3. mermaid.rs:87-92 — fallback decision:
   - `Some(Ok(art))` → return the art.
   - `Some(Err(Oversize::Width))` → `fallback(src, styles, max_width, too_wide = true)`.
   - `Some(Err(Oversize::Cells))` **or** `None` (no parser matched) →
     `fallback(..., too_wide = false)`.
   The fallback (defined later in the file) is always `Some(...)` — only blank input yields
   `None`.

Important consequence: any parser that *matches the header* but then hits an invalid
statement returns `None` from that parser, so `render` falls through to the *next* parsers
(which will fail on the header) and ends in the raw framed fallback. Parsers do not do
partial/lenient recovery — most statement-level errors abort the whole diagram.

## Core types (mermaid.rs:95-157)

- mermaid.rs:95-100 — `enum Shape { Rect, Round, Diamond }` (`Clone, Copy, PartialEq`).
- mermaid.rs:102-105 — `struct Node { label: String, shape: Shape }`.
- mermaid.rs:107-116 — `enum Head { None, Arrow, Circle, Cross, Triangle, DiamondFill, DiamondOpen }`.
- mermaid.rs:118-123 — `enum LineKind { Solid, Dotted, Thick }`.
- mermaid.rs:125-132 — `struct Edge { from: usize, to: usize, label: Option<String>, head_to: Head, head_from: Head, line: LineKind }`.
- mermaid.rs:134-140 — `enum Dir { Down, Up, Right, Left }`.
- mermaid.rs:142-146 — `struct Group { id: String, label: String, parent: Option<usize> }`.
- mermaid.rs:148-157 — `struct Graph`:
  - `nodes: Vec<Node>` — insertion order = first-mention order in source; layout depends on it.
  - `edges: Vec<Edge>` — source order.
  - `index: HashMap<String, usize>` — id → node index. Used only for `get`/`insert`; never
    iterated, so HashMap nondeterminism cannot leak into output. A Go `map[string]int` is safe.
  - `groups: Vec<Group>`, `node_group: Vec<Option<usize>>` (parallel to `nodes`, group at
    creation time), `cur_group: Option<usize>`, `over_cap: bool`, `dir: Dir`.

### impl Graph

#### node_index (mermaid.rs:160-177)

`fn node_index(&mut self, id: &str, label: Option<&str>, shape: Shape) -> Option<usize>`

- If `id` already known: when `label` is `Some`, **both** the label and the shape of the
  existing node are overwritten; returns the existing index. `node_group` is *not* updated —
  a node stays in the group it was first created in even if re-mentioned inside a subgraph.
- If new and `nodes.len() >= MAX_NODES` (128): set `over_cap = true`, return `None`.
- Otherwise: label defaults to the id itself; insert into `index`, push
  `Node { label, shape }`, push `cur_group` onto `node_group`; return new index.

#### node_label (mermaid.rs:179-186)

`fn node_label(&mut self, id: &str, label: &str) -> Option<usize>`

- Existing node: overwrite **label only** (shape untouched), return index.
- New node: delegates to `node_index(id, Some(label), Shape::Round)` — new nodes created
  through this path are `Round`.

## Flowchart parser

### parse_graph (mermaid.rs:188-259)

`fn parse_graph(src: &str) -> Option<Graph>`

1. mermaid.rs:189-192 — every source line is run through `split_statements` into one flat
   `statements` vec (statements never span lines).
2. mermaid.rs:194-199 — header = first statement (no statements → `None`). First
   whitespace token lowercased must equal exactly `"graph"` or `"flowchart"` (not a prefix).
3. mermaid.rs:200-210 — direction = second header token uppercased: `LR`→Right, `RL`→Left,
   `BT`→Up, anything else including missing/`TB`/`TD` → Down. Any further tokens on the
   header statement are silently discarded (so `graph LR A-->B` without a `;` loses the edge).
4. mermaid.rs:223-253 — for each remaining statement, dispatch on the lowercased first
   whitespace token:
   - `"subgraph"` (mermaid.rs:227-240): if `groups.len() >= MAX_GROUPS` (24) **or**
     `stack.len() >= MAX_GROUP_DEPTH` (6) → the whole parse fails (`None`), no truncation.
     Otherwise `parse_subgraph_decl(st["subgraph".len()..].trim())` (byte slice at 8; safe
     because the match is length-preserving even for mixed case), push a `Group` with
     `parent = stack.last()`, push its index on the stack, `cur_group` = top of stack.
   - `"end"` (mermaid.rs:241-245): pop stack, `cur_group` = new top. Note: *any* statement
     whose first word is case-insensitively `end` pops (e.g. `end --> B` would pop and be
     otherwise ignored). Pop on empty stack is a no-op.
   - `"classdef" | "class" | "style" | "linkstyle" | "click" | "direction"` → skipped
     entirely (mermaid.rs:246). `direction` inside subgraphs has no effect.
   - anything else → `parse_statement(st, &mut graph)`; afterwards if `graph.over_cap`
     (node or edge cap hit) → whole parse returns `None` (mermaid.rs:250-252).
5. mermaid.rs:255-258 — no nodes → `None`; else `Some(graph)`.

### parse_subgraph_decl (mermaid.rs:261-276)

`fn parse_subgraph_decl(rest: &str) -> (String, String)` returns `(id, label)`:

1. If `rest` starts with `"` and contains a closing `"`: id = the **raw** quoted text
   (entities NOT decoded), label = `decode_html_entities(quoted text)`. Text after the
   closing quote is discarded.
2. Else if `rest` contains `[`: id = text before `[` trimmed; label = text after `[` with
   **all** trailing `]` removed (`trim_end_matches(']')`), trimmed, then `clean_label`.
   Only used when both id and cleaned label are non-empty; otherwise falls through.
3. Fallback: `(rest, rest)` — full remaining text serves as both id and label, with no
   cleaning/decoding.

### split_statements (mermaid.rs:278-301) and flush_statement (mermaid.rs:303-309)

Single-line statement splitter, char by char:

- Tracks `in_quotes` (double quotes only). Inside quotes every char, including the closing
  `"`, is copied literally; `;` and `%%` are inert there.
- Outside quotes: `"` enters quote mode (char kept); `%` immediately followed by another
  `%` terminates the line (comment — everything before the `%%` is kept as part of the
  current statement; a lone `%` is literal); `;` flushes the current statement.
- After the loop the buffer is flushed.
- `flush_statement`: trims (Unicode whitespace); pushes only if non-empty; clears buffer.

So statements are always pre-trimmed and non-empty.

### parse_statement (mermaid.rs:311-357)

Parses one flowchart statement over a `Vec<char>` with index-based scanning:

1. `parse_node_group` at position 0; if it fails, the statement is silently ignored
   (mermaid.rs:315-317) — this is the only lenient path in the flowchart parser. Note that
   node registrations that happened before a mid-group failure persist in the graph.
2. Loop (mermaid.rs:320-356): skip spaces; stop at end of chars; `parse_link` (stop on
   failure); skip spaces; `parse_node_group` (stop on failure). For every pair
   `(f in prev) × (t in next)` (nested loops, `prev` outer, `next` inner — order matters
   for edge indices):
   - If `edges.len() >= MAX_EDGES` (512): set `over_cap`, return immediately.
   - Direction normalization (mermaid.rs:339-344): if `left == Arrow && right != Arrow`
     the edge is stored reversed: `from = t, to = f, head_to = Arrow, head_from = right`.
     Otherwise `from = f, to = t, head_to = right, head_from = left`. So `A <-- B` becomes
     an edge B→A; `A <--> B` stays A→B with Arrow on both ends; `A <--o B` becomes
     from=B, to=A, head_to=Arrow, head_from=Circle.
   - `label` cloned into each fan-out edge.
3. `prev = next` — chains like `A --> B --> C` produce edges A→B then B→C.

### parse_node_group (mermaid.rs:359-376)

`parse_node` for the first node, then repeatedly: skip spaces, and if the next char is
`&`, `parse_node` after it. A failing `parse_node` after `&` aborts the whole group
(`None` — but earlier nodes stay registered). Returns node indices in source order.

### skip_spaces (mermaid.rs:378-383)

Skips only `' '` and `'\t'`.

### is_id_char (mermaid.rs:385-387)

`c.is_alphanumeric() || c == '_'` — **Unicode** alphanumeric (Rust `is_alphabetic()
|| is_numeric()`, i.e. the `Alphabetic` property plus Nd/Nl/No). Porting note: Go's
`unicode.IsLetter` covers category L only, which is narrower than Rust's `Alphabetic`
(e.g. circled letters U+24B6 are Alphabetic but not L); `unicode.IsDigit` is Nd only —
use IsLetter||IsNumber plus Other_Alphabetic if exact parity matters for exotic ids.

### parse_node (mermaid.rs:389-434)

1. Skip spaces; consume a run of `is_id_char`; empty run → `None`.
2. Bracket dispatch on the char immediately after the id (no space allowed before bracket):
   - `[[` → `read_shape(i+2, "]]", Rect)` (subroutine)
   - `[(` → `read_shape(i+2, ")]", Round)` (cylinder)
   - `[`  → `read_shape(i+1, "]", Rect)`
   - `((` → `read_shape(i+2, "))", Round)` (circle)
   - `([` → `read_shape(i+2, "])", Round)` (stadium)
   - `(`  → `read_shape(i+1, ")", Round)`
   - `{{` → `read_shape(i+2, "}}", Diamond)` (hexagon)
   - `{`  → `read_shape(i+1, "}", Diamond)`
   - `>`  → `read_shape(i+1, "]", Rect)` (asymmetric)
   - anything else → no shape/label, position unchanged.
3. `shape.unwrap_or(Shape::Rect)`; `graph.node_index(&id, label, shape)`; returns
   `(index, position_after)`.

Edge cases: bare id with no bracket → `label = None`, so an existing node keeps its label
and shape; a bracketed empty label (`A[]`) produces `Some("")` and **overwrites** an
existing label with the empty string. Triple-circle `A(((x)))` is not special-cased: it is
parsed as `((` with closer `))`, the label text becomes `(x`, and the leftover `)` makes
the subsequent `parse_link` fail (rest of the statement dropped).

### read_shape (mermaid.rs:436-469)

`fn read_shape(chars: &[char], start: usize, closer: &str, shape: Shape) -> (Option<Shape>, Option<String>, usize)`

- `quoted` is decided up front: skip spaces/tabs from `start`; `quoted = first non-space
  char is '"'`. Only in that case do `"` chars toggle `in_quotes` (quote chars are still
  pushed into the text; `clean_label` strips them later).
- Scans until, outside quotes, the remaining chars start with the closer string; returns
  `(Some(shape), Some(clean_label(text)), index after closer)`.
- Unterminated shape: consumes to end of statement and still returns the cleaned text with
  position `chars.len()`.
- Quotes appearing mid-label (not first char) do NOT protect the closer.

## Label cleaning pipeline

### clean_label (mermaid.rs:471-492)

Exact order (order-sensitive):
1. `strip_html_tags(raw.trim())`, then `.trim()` again.
2. Strip one **matching** pair of surrounding double quotes, or else a matching pair of
   single quotes (both prefix and suffix must be present); then `.trim()` again.
3. If the result is wrapped in backticks (`` ` ... ` ``): `strip_markdown(inner.trim())`;
   otherwise keep as-is.
4. `decode_html_entities` on the final text (single decode point). Because tags are
   stripped **before** decoding, `<b>` is removed as markup while `&lt;b&gt;` survives as
   the literal text `<b>`.

### decode_html_entities (mermaid.rs:494-531) and ENTITY_LOOKAHEAD

- `ENTITY_LOOKAHEAD = 10` (mermaid.rs:494).
- Fast path: no `&` in the string → returned unchanged.
- Char-array scan. At each `&`: search for `;` at char indices `i+1 .. min(i+1+10, len)`
  (exclusive upper bound), i.e. the `;` must be within 10 chars after the `&`, giving a
  maximum entity body of 9 chars. If found and `decode_entity_body` succeeds → push the
  decoded char and resume **after** the `;`. Otherwise push a literal `&` and advance one
  char (so an `&` inside a failed entity can still start a new entity).
- Single pass, never re-scans emitted output: `&amp;lt;` → literal `&lt;`, not `<`.

### decode_entity_body (mermaid.rs:533-550)

- Named: `lt` `<`, `gt` `>`, `amp` `&`, `quot` `"`, `apos` `'`. Nothing else.
- Numeric: `#` + decimal, or `#x`/`#X` + hex, parsed as `u32`; must be a valid scalar
  value and **not** a control char (`char::is_control` = Unicode Cc only; Go's
  `unicode.IsControl` matches). Upstream comment: NUL collides with the CONT sentinel and
  ESC would inject ANSI into scrollback.
- Any failure → `None` → literal `&` handling above.

### strip_markdown (mermaid.rs:552-568)

For backtick-wrapped labels only:
1. Remove every `` ` `` char.
2. `replace("**", "")` then `replace("__", "")` (in that order, plain string replace).
3. Per remaining char: drop `*` and `_` **unless** the char sits between two Unicode
   alphanumerics (`i > 0 && prev.is_alphanumeric() && next.is_alphanumeric()`), which
   preserves `snake_case` interiors while removing emphasis markers.
4. `.trim()` the result.

### HTML_FORMAT_TAGS (mermaid.rs:570-573)

Exactly: `b, strong, i, em, u, s, strike, del, ins, mark, small, big, sub, sup, code,
kbd, samp, var, tt, span, font, q, abbr, cite, pre` (25 tags).

### strip_html_tags (mermaid.rs:575-598)

Scan; at `<` try `html_tag_at`:
- tag name lowercased `== "br"` → emit a single space `' '`, skip the tag (covers `<br>`,
  `</br>`, `<br/>`, `<br anything>`).
- name in `HTML_FORMAT_TAGS` → skip the tag entirely (opening or closing, attributes and
  all).
- otherwise (unknown tag, or not a well-formed tag) → the `<` is emitted literally and
  scanning continues at the next char. Unknown tags like `<div>` therefore remain verbatim
  in the label.

### html_tag_at (mermaid.rs:600-624)

After `<`: optional `/`; then a non-empty run of **ASCII** alphanumerics as the name; then
scan forward to `>` — encountering another `<` before `>` makes it not-a-tag (`None`);
missing `>` → `None`. Returns `(name, index just past '>')`. Attributes (any chars other
than `<` up to `>`) are allowed and discarded.

## Edge operator parsing

### is_link_char (mermaid.rs:626-628)

`'-' | '.' | '=' | '<' | '>'`.

### parse_link (mermaid.rs:630-709)

Returns `Option<(left: Head, right: Head, line: LineKind, label: Option<String>, next_pos)>`.

1. Skip spaces. **Left head**: if current char is `o`/`x` AND the next char is one of
   `-` `.` `=` → left = Circle/Cross, consume one char (mermaid.rs:636-642).
2. **op1**: maximal run of link chars; empty → `None` (not a link).
3. If left is still None and op1 starts with `<` → left = Arrow (mermaid.rs:651-653).
4. `line = line_kind(op1)`; `right = Arrow` iff op1 contains `>`.
5. If right is None, try `trailing_head` at the current position (an `o`/`x` followed by
   end/space/tab/`|`/`&`/`;`) → right = Circle/Cross, consume it (mermaid.rs:660-665).
6. **Pipe label** (mermaid.rs:667-678): if the next char is `|`: take chars up to the next
   `|` (or end), `clean_label` them, consume the closing `|` if present, and return.
7. **Inline text label** (mermaid.rs:680-706), only when right == None (so `A -- text --> B`
   / `A -. text .- B` forms): skip spaces; scan `j` until the first link char.
   Conditions: `j < len`, `j > text_start` (non-empty text), and `chars[j]` is one of
   `-` `.` `=` `>` (NOT `<` — `A -- x <thing` does not match). Then:
   - text = raw chars `text_start..j` (includes trailing spaces; `clean_label` trims).
   - op2 = maximal run of link chars from j.
   - right = Arrow if op2 contains `>`; else `trailing_head` after op2; else None.
   - `if line == Solid { line = line_kind(op2) }` — op2 can upgrade the line style only
     when op1 was solid (`A -. text .-> B` is Dotted from op1 already; `A -- text ==> B`
     becomes Thick from op2).
   - Return with position after op2/head.
8. Default: return `(left, right, line, None, position after op1/head)` — a following
   non-label token is then parsed as the target node by `parse_statement`.

Bidirectional `<-->` yields left=Arrow, right=Arrow (kept unreversed by parse_statement).
`x--x` / `o--o` yield Cross/Circle on both ends via steps 1 and 5.

### line_kind (mermaid.rs:711-719)

Contains `=` → Thick; else contains `.` → Dotted; else Solid. (`=` outranks `.`.)

### trailing_head (mermaid.rs:721-731)

`o` → Circle, `x` → Cross, but only when the following char is one of: end-of-input,
space, tab, `|`, `&`, `;`. Otherwise `None` (e.g. `--ox` is not a head; `--order` keeps
`order` as a node id).

### non_empty (mermaid.rs:733-735)

`String -> Option<String>`, `None` for empty.

## State diagram parser

### parse_state (mermaid.rs:737-811)

1. Same `split_statements` pass. Header's first token lowercased must **start with**
   `"statediagram"` (accepts `stateDiagram`, `stateDiagram-v2`).
2. Fresh graph, `dir = Down`.
3. `in_note` flag: a `note` statement **without** `:` sets `in_note`; all statements are
   then skipped until one equals (case-insensitive) `"end note"`. A `note ... : text`
   one-liner is simply skipped.
4. Per-statement dispatch on lowercased first word (mermaid.rs:771-801):
   - `"direction"`: second token uppercased LR/RL/BT → Right/Left/Up, else Down.
   - `"note"`: see above.
   - `"state"` → `parse_state_decl` (failure aborts the whole parse via `?`).
   - `"classdef" | "class" | "hide" | "scale" | "}" | "--"` → skipped (composite-state
     close brace and concurrency separator lines are ignored; composite nesting is NOT
     tracked — inner statements are processed flat, no groups are created).
   - otherwise: contains `"-->"` → `parse_transition`, else `parse_state_desc`; either
     failing aborts the whole parse.
   - After each statement, `over_cap` → `None`.
5. Empty nodes → `None`.

### parse_state_decl (mermaid.rs:813-845)

`rest = st["state".len()..].trim().trim_end_matches('{').trim()` (all trailing `{`
removed — handles `state X {`).

- Empty rest → Ok, no-op.
- Quoted form `state "desc" as id` (mermaid.rs:818-827): label = text inside the first
  quote pair; id = remainder trimmed with **prefix** `"as"` stripped (plain
  `strip_prefix("as")`, no whitespace requirement — `"asfoo"` would strip to `"foo"`),
  then trimmed; if there is no `as` remainder the id **is the label text**. Registers via
  `node_label(id, decode_html_entities(label))`.
- Stereotype form (mermaid.rs:828-838): if rest contains `<<`, stereo = text after `<<`
  with all trailing `>` removed then trimmed; only `"choice"` selects `Shape::Diamond`
  (fork/join/others stay Round). id = text before `<<`, trimmed; `stereotyped = true`.
- id empty or containing any whitespace → `None` (aborts parse_state).
- `label = if stereotyped { Some(id) } else { None }` — a stereotyped decl passes
  `Some(label)` so it overwrites label AND shape of an existing node; a plain
  `state Foo` leaves an existing node untouched. `graph.node_index(id, label, shape)`.

### parse_transition (mermaid.rs:847-900)

Handles chained `A --> B --> C` with per-segment labels. Loop over `split_once("-->")`:

- `from_id = lhs.trim_end().trim_end_matches('-').trim()` (extra dashes from longer
  arrows removed; note this also eats legitimate trailing `-` in ids).
- Chain bookkeeping: on iterations after the first, `from_id` must be empty (the lhs
  between two `-->`s was already consumed as the previous target) — otherwise `None`;
  on the first iteration `from_id` must be non-empty.
- `from = state_endpoint(graph, from_id, is_source = true)`.
- Target: `to_part` = rhs up to the next `-->` (`tail` keeps the `-->` for the next
  iteration; mermaid.rs:866-869). `to_part.split_once(':')` extracts the label:
  `non_empty(decode_html_entities(l.trim()))` — decoded but NOT clean_label'd.
- `to_id = to_part.trim_start().trim_start_matches('>').trim_end().trim_end_matches('-').trim()`
  (the leading-`>` strip handles arrows longer than `-->` such as `--->`).
- Empty `to_id` → `None`. `to = state_endpoint(..., false)`.
- `edges.len() >= MAX_EDGES` → `over_cap = true` and return `Some(())` (caller then sees
  over_cap and fails the parse).
- Edge: `head_to = Arrow`, `head_from = None`, `line = Solid`.

### state_endpoint (mermaid.rs:902-908)

`"[*]"` maps to synthetic node key `"[*]start"` when source, `"[*]end"` when target, with
label `"●"` (U+25CF) and Shape::Round (label passed as `Some`, so repeat mentions keep
re-setting it). All other ids → `node_index(id, None, Shape::Round)`.

### parse_state_desc (mermaid.rs:910-924)

- `id : desc` form: id trimmed, must be non-empty with no whitespace; desc trimmed,
  non-empty; `node_label(id, decode_html_entities(desc))` (again no clean_label).
- Else if the whole statement has no whitespace → bare state id, `node_index(st, None, Round)`.
- Else → `None` (aborts parse_state — any free-text line kills the diagram).

## Class diagram parser

### Constants (mermaid.rs:926-942)

- `MAX_MEMBERS = 8` (mermaid.rs:926).
- `CLASS_OPS: &[(&str, Head, Head, LineKind)]` (mermaid.rs:927-942), scanned **in this
  exact order** (tuple = op, head_from, head_to, line):

| # | op | head_from | head_to | line |
|---|------|-----------|---------|------|
| 1 | `<\|--` | Triangle | None | Solid |
| 2 | `--\|>` | None | Triangle | Solid |
| 3 | `<\|..` | Triangle | None | Dotted |
| 4 | `..\|>` | None | Triangle | Dotted |
| 5 | `*--` | DiamondFill | None | Solid |
| 6 | `--*` | None | DiamondFill | Solid |
| 7 | `o--` | DiamondOpen | None | Solid |
| 8 | `--o` | None | DiamondOpen | Solid |
| 9 | `<--` | Arrow | None | Solid |
| 10 | `-->` | None | Arrow | Solid |
| 11 | `<..` | Arrow | None | Dotted |
| 12 | `..>` | None | Arrow | Dotted |
| 13 | `--` | None | None | Solid |
| 14 | `..` | None | None | Dotted |

(Dotted `*`/`o` variants like `*..` do not exist upstream.)

### ClassInfo (mermaid.rs:944-949)

`#[derive(Default, Clone)] struct ClassInfo { annotation: Option<String>, attrs: Vec<String>, methods: Vec<String> }`
— shared by class and ER parsers.

### parse_class (mermaid.rs:951-1073)

1. Header first token lowercased must **start with** `"classdiagram"`.
2. Body mode: while `cur_class` is set, `"}"` closes it, everything else goes to
   `push_member(&mut infos[ci], st)` (mermaid.rs:980-987) — no validation, never fails.
3. Otherwise dispatch on lowercased first word:
   - `"direction"` — same LR/RL/BT/Down mapping (mermaid.rs:990-1004).
   - `"note" | "callback" | "click" | "link" | "style" | "cssclass" | "classdef" |
     "namespace" | "}"` → skipped (mermaid.rs:1005-1006). `namespace Foo {` bodies are
     therefore parsed flat; the closing `}` is skipped by the `"}"` arm.
   - `"class"` (mermaid.rs:1007-1022): rest = `st["class".len()..].trim()`; a trailing
     `{` (strip_suffix, single) sets `open` and is trimmed off. Name must be non-empty
     and contain no whitespace or the whole parse fails. `node_index(name, None, Rect)`,
     `sync_infos`, and if open → `cur_class = Some(idx)`.
   - Annotation statement `<<interface>> Name` (mermaid.rs:1025-1035): strip `<<`,
     `split_once(">>")` (missing `>>` aborts the parse via `?`), name trimmed, non-empty,
     no whitespace; `node_index`, `sync_infos`, `infos[idx].annotation = Some(ann.trim())`.
   - Relation via `parse_class_relation` (mermaid.rs:1036-1053): register both endpoints
     with `node_index(.., None, Rect)` (from first, then to — index order), `sync_infos`
     after each; `edges.len() >= MAX_EDGES` → return `None` directly (no over_cap flag);
     push edge with the table's head_from/head_to/line and composed label.
   - `id : member` (mermaid.rs:1054-1064): id non-empty, no whitespace, member non-empty;
     `node_index(id, None, Rect)`, `push_member`.
   - Anything else → `None` (mermaid.rs:1065) — unrecognized statement kills the diagram.
4. Empty nodes → `None`; final `sync_infos`; returns `(graph, infos)`.

### sync_infos (mermaid.rs:1075-1079)

Pads `infos` with `ClassInfo::default()` until `infos.len() == graph.nodes.len()`.

### push_member (mermaid.rs:1081-1099)

- `<<ann>>` member: sets `info.annotation = Some(ann.trim())` if `>>` present; if `>>`
  is missing the member is silently dropped. Returns either way.
- Otherwise `member = decode_html_entities(&display_generics(raw.trim()))` — generics
  conversion happens BEFORE entity decoding.
- Classified: contains `(` → `methods`, else `attrs`.
- Cap: `len < 8` → push; `len == 8` → push `"…"` (U+2026) once (list grows to 9 and all
  later members are dropped because 9 > 8).

### parse_class_relation (mermaid.rs:1101-1157)

- Scan char positions left to right (`for pos in 0..chars.len()`); at each position try
  the CLASS_OPS in table order; the **first match wins** (leftmost position, then table
  order breaks ties — so `<|--` beats `<--` beats `--` at the same position).
  Byte-position lookups go through `char_byte`.
- Guards against matching inside identifiers: an op starting with `o` (`o--`) is rejected
  when the preceding char is an id char (e.g. `foo--bar`); an op ending with `o` (`--o`)
  is rejected when the following char is an id char (e.g. `A--order`). The following-char
  offset uses `pos + op.chars().count()`.
- `lhs` = text before the op, trimmed; `rhs` = text after, trimmed.
- Cardinalities: `strip_cardinality_suffix(lhs)` and `strip_cardinality_prefix(rhs)` —
  raw quoted strings, NOT decoded or cleaned.
- `rhs.split_once(':')` → `(to_id, rel_label)`; rel_label =
  `non_empty(decode_html_entities(l.trim()))`.
- lhs/to_id must be non-empty and contain no whitespace, else `None`.
- Composite label (mermaid.rs:1141-1148): `[card_from, rel_label_or_empty, card_to]`,
  filter out empties, join with a single space, `non_empty`. E.g.
  `A "1" --> "many" B : uses` → label `1 uses many`.
- Returns `(lhs, to_id, head_from, head_to, line, label)`; the edge stores from=lhs node,
  to=rhs node.

### char_byte (mermaid.rs:1159-1164)

Char position → byte offset via `char_indices().nth`; past-the-end → `s.len()`.

### strip_cardinality_suffix (mermaid.rs:1166-1174)

`trim_end`; if it ends with `"` and the remainder contains an earlier `"` (found with
`rfind`, i.e. the **last** other quote): returns (text before that quote, trim_end'd;
text between the quotes). Otherwise (trimmed text, empty string).

### strip_cardinality_prefix (mermaid.rs:1176-1184)

Mirror image: `trim_start`; leading `"` plus `find` of the next `"`; returns (text after
the closing quote, trim_start'd; text between).

### display_generics (mermaid.rs:1186-1198)

Every `~` is replaced by alternating `<` / `>` (stateful toggle across the whole string,
starting with `<`). `List~T~` → `List<T>`; an odd number of `~` leaves an unbalanced `<`.

## ER diagram parser

### parse_er (mermaid.rs:1200-1284)

1. Header first token must equal (`eq_ignore_ascii_case`) exactly `"erdiagram"` — note
   this is exact equality, unlike the prefix matching used for state/class headers.
2. Body mode: while `cur_entity` set, `"}"` closes; other statements →
   `push_er_attribute` (never fails).
3. Relationship statements, detected by `split_er_relationship`:
   - The relation part must consist of **exactly 3** whitespace tokens `[lhs, op, rhs]`
     (slice pattern; anything else → whole parse fails). So an aliased entity with spaces
     (`C["The customer"] ||--o{ X`) breaks the diagram.
   - `parse_er_op(op)` → `(card_l, card_r, line)`.
   - `er_entity` for lhs then rhs (index order).
   - `edges.len() >= MAX_EDGES` → `None`.
   - `rel_label = label_part.map(clean_label).unwrap_or_default()` (this one DOES go
     through clean_label, unlike class relation labels).
   - Label = `[card_l, rel_label, card_r]` filter non-empty, join with `" "`, `non_empty`.
     E.g. `CUSTOMER ||--o{ ORDER : places` → `1 places 0..*`.
   - Edge with `head_to = None`, `head_from = None`, line from op.
4. Entity declaration (mermaid.rs:1266-1276): optional single trailing `{`
   (strip_suffix) sets `open`; decl trimmed must be exactly one whitespace token;
   `er_entity`; open → `cur_entity = Some(idx)`.
5. Empty nodes → `None`; final `sync_infos`.

### er_entity (mermaid.rs:1286-1299)

- Token containing `[`: id = text before `[`; label = `clean_label` of text after with
  all trailing `]` removed; both must be non-empty; registered via `node_label` — note a
  **new** aliased entity therefore gets `Shape::Round`, while a plain entity gets
  `node_index(token, None, Shape::Rect)`.
- Always `sync_infos` after.

### split_er_relationship (mermaid.rs:1301-1308)

`split_once(':')` on the whole statement → (rel, Some(trimmed label)) or (st, None).
It is a relationship iff **any** whitespace token of the rel part parses as an ER op.

### parse_er_op (mermaid.rs:1310-1320)

Token must be ASCII and exactly 6 bytes. Middle `tok[2..4]`: `"--"` → Solid, `".."` →
Dotted, else `None`. Left card = `er_card(tok[..2])`, right card = `er_card(tok[4..6])`;
either failing → `None`.

### er_card (mermaid.rs:1322-1330)

| token | cardinality string |
|---|---|
| `\|o` or `o\|` | `0..1` |
| `\|\|` | `1` |
| `}o` or `o{` | `0..*` |
| `}\|` or `\|{` | `1..*` |

Both orientations map to the same display string.

### push_er_attribute (mermaid.rs:1332-1349)

- Collect whitespace tokens until (exclusive) the first token starting with `"` (ER
  attribute comments are dropped). No tokens → no-op.
- `decode_html_entities(parts.join(" "))` — internal whitespace collapses to single
  spaces. Always appended to `attrs` (never `methods`), with the same 8 + `"…"` cap as
  `push_member`.

## render_class (mermaid.rs:1351-1381)

`fn render_class(graph, infos, styles, max_width) -> Result<MermaidArt, Oversize>`
(shared by class and ER diagrams):

- Builds one `NodeExtra::Compartments` per node (zip of nodes and infos — lengths equal
  thanks to final `sync_infos`): always exactly 3 compartments
  `[title, attrs.clone(), methods.clone()]`, where title is
  `["«{annotation}»"]` (guillemets U+00AB/U+00BB via `format!("«{a}»")`) prepended when an
  annotation exists, followed by `display_generics(&node.label)` (so `~` in class names
  also renders as angle brackets).
- `layout_canvas(graph, &extras, max_width)?` (defined after this section).
- Post-layout flips: `Dir::Up` → `canvas.flip_vertical()`, `Dir::Left` →
  `canvas.flip_horizontal()`, `Right`/`Down` → nothing here (Right handling lives in
  layout_canvas).
- `canvas.to_lines(styles)` → `MermaidArt`.
