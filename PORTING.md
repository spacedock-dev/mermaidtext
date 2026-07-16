# PORTING.md — mermaidtext Go port of the grok-build terminal Mermaid renderer

This document is the porting contract for the Go implementation. Line anchors
(`mermaid.rs:NNN`) refer to the vendored pinned copy at `upstream/mermaid.rs`.
Full section-by-section inventories live in `docs/upstream-inventory/`
(`parsers.md`, `layout.md`, `sequence-fallback.md`, `tests.md`).

## 1. Provenance

- **Upstream repository:** https://github.com/xai-org/grok-build
- **Commit (pinned):** `b189869b7755d2b482969acf6c92da3ecfeffd36`
- **Source file:** `crates/codegen/xai-grok-markdown/src/mermaid.rs`
- **License:** Apache License 2.0 (text in `LICENSE`; see `THIRD_PARTY_NOTICES.md`)
- **Vendored copy:** `upstream/mermaid.rs` is a verbatim copy of the pinned
  source file (5237 lines), kept for provenance and parity comparison. It is
  the sole reference for the port; do not consult upstream `main`.

The parity target: the Go implementation's plain-line output must be
byte-identical to upstream's `plain_lines` for all PORTABLE tests (section 6).

## 2. Diagram family inventory

Parser dispatch order in `render` (mermaid.rs:70-85), first match wins:
`parse_graph` → `parse_state` → `parse_class` → `parse_er` → `parse_sequence`.
A parser that matches the header but then hits an invalid statement returns
failure for the whole diagram; there is no partial recovery (mermaid.rs:87-92
falls through to the framed-source fallback).

### graph / flowchart (`parse_graph`, mermaid.rs:188-259)

- **Header:** first token lowercased must equal exactly `graph` or `flowchart`.
- **Directions** (second header token, uppercased): `LR`→Right, `RL`→Left,
  `BT`→Up, anything else including `TB`/`TD`/missing → Down (mermaid.rs:200-210).
  Extra header tokens are silently discarded.
- **Node shapes** (mermaid.rs:389-434): `[..]`→Rect, `[[..]]` subroutine→Rect,
  `>..]` asymmetric→Rect, `(..)`→Round, `((..))` circle→Round, `([..])`
  stadium→Round, `[(..)]` cylinder→Round, `{..}`→Diamond, `{{..}}`
  hexagon→Diamond. Only three shapes exist; Diamond has no diamond geometry —
  it draws with rounded corners exactly like Round (mermaid.rs:2710).
- **Edges** (mermaid.rs:630-731): solid `--`, dotted `-.-`, thick `==` lines;
  arrowheads `>`, circle `o`, cross `x` on either end; bidirectional `<-->`;
  reversed `<--` stored as a forward edge with swapped endpoints
  (mermaid.rs:339-344); pipe labels `|text|`; inline labels `A -- text --> B`;
  chained statements `A --> B --> C`; fan-out `A & B --> C & D` (full cross
  product).
- **Subgraphs:** nested titled frames, quoted/bracketed/id-only titles
  (mermaid.rs:261-276); a node keeps the group it was first created in;
  a subgraph id that is also referenced as a node becomes a frame proxy for
  edges (mermaid.rs:1947-1952); empty subgraphs are dropped.
- **Skipped statements:** `classDef`, `class`, `style`, `linkStyle`, `click`,
  `direction` (mermaid.rs:246). `direction` inside a subgraph has no effect.
- **Known-unsupported / quirks:** styling and interactivity are ignored;
  triple-circle `A(((x)))` is not special-cased and misparses (label `(x`,
  rest of statement dropped); any statement whose first word is `end` pops the
  subgraph stack; statements failing node parse at position 0 are silently
  ignored (the only lenient path, mermaid.rs:315-317); exceeding
  MAX_NODES/MAX_EDGES/MAX_GROUPS/MAX_GROUP_DEPTH fails the whole parse.

### stateDiagram (`parse_state`, mermaid.rs:737-811)

- **Header:** first token lowercased must *start with* `statediagram`
  (accepts `stateDiagram` and `stateDiagram-v2`).
- **Supported:** `[*]` start/end markers (synthetic nodes labeled `●`,
  mermaid.rs:902-908); transitions `-->` including chains
  `A --> B --> C` and `: label` per segment (labels entity-decoded but NOT
  clean_label'd, mermaid.rs:847-900); `--->` and longer arrows tolerated;
  `state "desc" as id`; `<<choice>>` stereotype → Diamond shape (fork/join
  and other stereotypes stay Round, mermaid.rs:828-838); `id : description`;
  `direction LR/RL/BT`; notes (inline `note ... : text` and block
  `note ... / end note`) are skipped without failing.
- **Composite states:** `state X {` bodies are flattened — inner statements
  are processed flat, no groups/frames are created; `}` and concurrency `--`
  lines are ignored (mermaid.rs:790-792).
- **Skipped statements:** `classDef`, `class`, `hide`, `scale`, `}`, `--`.
- **Known-unsupported:** rendered notes, composite-state frames, fork/join
  bars, concurrency regions. Any free-text statement (whitespace but no `:`
  and no `-->`) aborts the parse → fallback (mermaid.rs:910-924). A dangling
  chain (`A --> B -->`) aborts.

### classDiagram (`parse_class`, mermaid.rs:951-1073)

- **Header:** first token lowercased must *start with* `classdiagram`.
- **Supported:** `class X { ... }` bodies and `id : member` colon-form members
  (merged into the same class); annotations `<<interface>> Name` and `<<ann>>`
  members, rendered as `«ann»` (mermaid.rs:1364-1366); 14 relation operators
  scanned leftmost-position-first, table order breaks ties
  (`CLASS_OPS`, mermaid.rs:927-942): `<|--`, `--|>`, `<|..`, `..|>` (Triangle),
  `*--`, `--*` (DiamondFill), `o--`, `--o` (DiamondOpen), `<--`, `-->`
  (Arrow), `<..`, `..>` (dotted Arrow), `--`, `..` (bare); cardinalities
  `"1" --> "many"` folded into the edge label as
  `<from-card> <label> <to-card>` (mermaid.rs:1141-1148); generics `List~T~`
  displayed as `List<T>` (mermaid.rs:1186-1198); `direction`.
- **Members:** classified by `(` (methods vs attrs); capped at MAX_MEMBERS=8
  per list, the 9th entry becomes `…` and the rest are dropped
  (mermaid.rs:1081-1099).
- **Skipped statements:** `note`, `callback`, `click`, `link`, `style`,
  `cssClass`, `classDef`, `namespace` (namespace bodies parse flat), `}`.
- **Known-unsupported:** dotted composition/aggregation (`*..`, `o..` are not
  in CLASS_OPS); lollipop interfaces; class names with whitespace (parse
  fails); any unrecognized statement aborts the parse → fallback
  (mermaid.rs:1065).

### erDiagram (`parse_er`, mermaid.rs:1200-1284)

- **Header:** first token must equal exactly `erdiagram`
  (ASCII-case-insensitive) — exact match, unlike the prefix-matched state and
  class headers.
- **Supported:** entity declarations (bare, or with attribute blocks
  `ENTITY { ... }`); bracket aliases `p[Person]` / `a["Bank Account"]`
  (new aliased entities get Shape::Round; plain entities Rect,
  mermaid.rs:1286-1299); relationships with exactly-6-byte ASCII ops
  (mermaid.rs:1310-1330): cardinality halves `|o`/`o|`→`0..1`, `||`→`1`,
  `}o`/`o{`→`0..*`, `}|`/`|{`→`1..*`; middle `--`→Solid, `..`→Dotted;
  `: label` (clean_label'd) folded as `<left-card> <label> <right-card>`,
  e.g. `CUSTOMER ||--o{ ORDER : places` → `1 places 0..*`. Edges never have
  arrowheads.
- **Attributes:** whitespace tokens joined by single spaces, quoted trailing
  comments dropped, entity-decoded; always appended to `attrs`; same 8 + `…`
  cap as class members (mermaid.rs:1332-1349).
- **Known-unsupported:** the relationship part must be exactly 3 whitespace
  tokens, so an aliased entity containing spaces on a relationship line breaks
  the diagram (mermaid.rs:1252 area); there is no `direction` statement (it
  parses as neither relationship nor single-token entity declaration → parse
  fails → fallback); any unknown statement aborts → fallback.

### sequenceDiagram (`parse_sequence`, mermaid.rs:3070-3177)

- **Header:** first token must equal `sequencediagram` case-insensitively.
- **Supported:** `participant` / `actor` with ` as ` aliases (first
  occurrence, case-sensitive split); participant order = first-mention order;
  8 message operators tried in table order at each scan position
  (`SEQ_OPS`, mermaid.rs:3007-3016): `-->>`, `->>`, `--x`, `-x`, `--)`, `-)`,
  `-->`, `->` — async `--)`/`-)` render identically to `-->>`/`->>`;
  self-messages; `Note over A,B` / `note left of` / `note right of`
  (3-row boxes; lifelines pass behind them); `autonumber` (prefix `N. `);
  `loop`/`alt`/`opt`/`par`/`critical`/`break` with `else`/`and`/`option`
  rendered as full-width divider rules labeled with the raw statement text
  (no frames/nesting, `end` renders a ` end ` divider); `rect`/`box` blocks
  are invisible and their `end` is silent (mermaid.rs:3139-3149); leading
  `+`/`-` activation shorthand after the operator is stripped
  (mermaid.rs:3225-3227).
- **No-op statements:** `activate`, `deactivate`, `create`, `destroy`,
  `title`, `acctitle`, `accdescr`, `links`, `link`, `properties`
  (mermaid.rs:3108-3109). `create participant D` does NOT register D.
- **Known-unsupported:** bidirectional `<<->>` (misparses — the `<<` folds
  into the from-id); activation bars; block frames; `autonumber off` still
  ENABLES numbering (the token after `autonumber` is ignored); participant
  boxes are drawn twice (top and bottom rows). Malformed notes, messages with
  empty from/to ids, or any statement with no operator abort the parse →
  fallback.

## 3. Safety caps and named limits

| Name | Value | Anchor | Meaning |
|---|---|---|---|
| `MAX_LABEL` | 28 | mermaid.rs:29 | Max display columns for edge/self-loop labels (`fit_label` in `place_label`; label width contributions to canvas sizing are capped here) |
| `PAD` | 1 | mermaid.rs:30 | Horizontal padding inside node/note boxes |
| `GAP_X` | 3 | mermaid.rs:31 | Horizontal separation between sibling nodes (TD); LR base gap is `(GAP_X+1).max(max_label+3)` |
| `GAP_Y` | 2 | mermaid.rs:32 | Minimum vertical gap between ranks (TD), max'd with bus tracks + 1 |
| `WRAP_WIDTH` | 24 | mermaid.rs:35 | Node labels wrap to at most this many display columns per line; sequence participant labels are `fit_label`'d to it |
| `MAX_LINES` | 4 | mermaid.rs:36 | Max wrapped label lines; overflow truncated with `…` |
| `LABEL_BREAK_CHARS` | `['_','-','.','/']` | mermaid.rs:41 | Preferred break points when a single word exceeds WRAP_WIDTH (break char stays at end of line) |
| `CONT` | `'\u{0}'` (NUL) | mermaid.rs:43 | Sentinel for wide-glyph continuation cells; never emitted in output |
| `MAX_NODES` | 128 | mermaid.rs:44 | Max nodes (flowchart/state/class/ER) and sequence participants; exceeding fails the parse → fallback |
| `MAX_EDGES` | 512 | mermaid.rs:45 | Max edges, and max sequence items (messages + notes + dividers); exceeding fails the parse → fallback |
| `MAX_GROUPS` | 24 | mermaid.rs:46 | Max subgraphs; exceeding fails the parse |
| `MAX_GROUP_DEPTH` | 6 | mermaid.rs:47 | Max subgraph nesting depth; exceeding fails the parse |
| `MAX_CANVAS_CELLS` | `1 << 21` = 2,097,152 | mermaid.rs:48 | Max `w*h` canvas cells (saturating mul); exceeding → `Oversize::Cells` → fallback without hint |
| `ENTITY_LOOKAHEAD` | 10 | mermaid.rs:494 | The `;` of an HTML entity must appear within 10 chars after `&` (max 9-char entity body) |
| `MAX_MEMBERS` | 8 | mermaid.rs:926 | Max class members per list (attrs and methods separately) and ER attributes; the 9th entry becomes `…`, later ones dropped |
| `SEQ_GAP` | 5 | mermaid.rs:3006 | Minimum horizontal gap between adjacent sequence lifelines |

## 4. Fallback modes

The `fallback` renderer (mermaid.rs:3506-3574) frames the raw mermaid source
in a rounded box titled ` mermaid: <first_word(src)> ` (title never
truncated; `first_word` yields `diagram` for all-whitespace source —
unreachable via `render`, which returns nothing for blank input). Body lines
are `trim_end`'d, leading blank lines dropped, and hard-chunked to
`max(max_width - 4, 8)` columns when a max width is set (mermaid.rs:3576-3599).

Trigger conditions (decided in `render`, mermaid.rs:87-92):

| Mode | Trigger | Rendering |
|---|---|---|
| **unsupported** | No parser matched the header (e.g. `gantt`, `pie`) → all parsers return None | Framed source, no hint (`too_wide = false`) |
| **invalid** | A parser matched the header but a statement failed, or a node/edge/group cap was exceeded → that parser returns None | Identical to unsupported — the two are indistinguishable in output |
| **too-wide** | Layout returned `Err(Oversize::Width)`: `canvas_w > max_width` (height is never checked) | Framed source **plus** the hint appended below the box, word-wrapped to `max_width` (styled: border style + italic). Exact hint (mermaid.rs:3503, note the U+2014 em dash): `This diagram is too wide to display here — open the image to view it in full.` |
| **oversize** | Layout returned `Err(Oversize::Cells)`: `canvas_w * canvas_h > MAX_CANVAS_CELLS` | Framed source, no hint (same output as unsupported) |
| **blank input** | `src.trim()` empty (mermaid.rs:66-68) | No art at all — the only case where `render` produces nothing |

## 5. Rust → Go map

Planned package layout: one flat Go package (white-box tests need internal
access, see section 6) plus a CLI under `cmd/`.

| Go file | Upstream sections (mermaid.rs anchors) |
|---|---|
| `art.go` | `MermaidStyles` → Role enum (:14-21), `MermaidArt` → `Art` (:23-27), `render` entry point and parser dispatch (:61-93), `style_for` → role mapping (:1615) |
| `limits.go` | All named constants (:29-48), `MAX_MEMBERS` (:926), `ENTITY_LOOKAHEAD` (:494), `SEQ_GAP` (:3006) |
| `width.go` | `char_width` (:50), `is_id_char` (:385) and the Rust `char::is_alphanumeric` shim |
| `statements.go` | `split_statements` (:278, shared by every parser), `flush_statement` (:303), `skip_spaces` (:378) |
| `graph.go` | `Shape` (:95), `Node` (:102), `Head` (:107), `LineKind` (:118), `Edge` (:125), `Dir` (:134), `Group` (:142), `Graph` (:148), `node_index` (:160), `node_label` (:179) |
| `parse_flowchart.go` | flowchart arm of `render` → `renderFlowchart` (:70-77, :87-92), `parse_graph` (:188), `parse_subgraph_decl` (:261), `parse_statement` (:311), `parse_node_group` (:359), `parse_node` (:389), `read_shape` (:436), `is_link_char` (:626), `parse_link` (:630), `line_kind` (:711), `trailing_head` (:721), `non_empty` (:733, as the empty-string convention), ASCII case helpers |
| `labels.go` | `clean_label` (:471), `decode_html_entities` (:494), `decode_entity_body` (:533), `strip_markdown` (:552), `HTML_FORMAT_TAGS` (:570), `strip_html_tags` (:575), `html_tag_at` (:600), `wrap_label` (:2620), `fit_label` (:2692) |
| `parse_state.go` | `parse_state` (:737), `parse_state_decl` (:813), `parse_transition` (:847), `state_endpoint` (:902), `parse_state_desc` (:910), the state arm of `render` as `renderState` (:78, :87-92); `dirFromToken`/`secondField`/`containsWhitespace` helpers shared with the class parser |
| `parse_class.go` | `CLASS_OPS` (:927), `ClassInfo` (:944), `parse_class` (:951), `sync_infos` (:1075), `push_member` (:1081), `parse_class_relation` (:1101), `char_byte` (:1159, folded into `parseClassRelation` as incremental byte-offset tracking — section 7, item 10), `strip_cardinality_suffix` (:1166), `strip_cardinality_prefix` (:1176), `display_generics` (:1186), the class arm of `render` as `renderClassDiagram` (:80, :87-92); `joinLabelParts` (the label-fold idiom at :1141/:1248, shared with the ER parser) |
| `parse_er.go` | `parse_er` (:1200), `er_entity` (:1286), `split_er_relationship` (:1301), `parse_er_op` (:1310), `er_card` (:1322), `push_er_attribute` (:1332), the ER arm of `render` as `renderERDiagram` (:83, :87-92) |
| `canvas.go` | Direction bits `U/D/L/R` (:1383), `Cls` (:1388), `STY_*` (:1397), `Canvas` and methods `new`/`idx`/`set`/`add_bits`/`blit`/`junction`/`seg_v`/`seg_h`/`finalize_mask`/`flip_vertical`/`flip_horizontal`/`to_lines` (:1401-1613), `mask_char` (:1625), `dotted_char` (:1642), `thick_char` (:1650), `flip_glyph_v` (:1667), `flip_glyph_h` (:1693) |
| `layout.go` | `Oversize` (:54-58), `Placed` (:1719), `NodeSizes` (:1729), `layout_flowchart` (:1738), `NodeExtra` (:1757; Plain, Frame, and Compartments variants), `layout_canvas` (:1763), `bus_spans_td` (:2144), `lane_spans` (:2171), `place_td` (:2194), `place_lr` (:2295), `RoutePlan` (:2390), `assign_tracks` (:2398), `order_ranks` (:2426), `sort_by_barycenter` (:2488), `count_crossings` (:2506), `assign_positions` (:2527), `relax_rank` (:2576), `draw_box` (:2710), `head_glyph` (:2793), `place_label` (:2919), `compute_ranks` (:2945), `dfs_dag` (:2976), `canvasArt` blank-row adapter (section 7, item 4) |
| `grouped.go` | `Item` (:1936), `render_grouped` (:1942), `build_scope` (:2028), `draw_frame` (:2135), `draw_seq_text` (:3488, shared — the sequence and class slices must reuse this, not redefine it) |
| `route.go` | `route_forward` (:2760), `route_self` (:2810), `route_back` (:2835), `route_forward_lr` (:2865), `route_back_lr` (:2894) |
| `class_layout.go` | `render_class` (:1351, shared by class and ER diagrams), `draw_class_box` (:2104); the `Compartments` sizing branches live with `layout_canvas` in layout.go |
| `parse_sequence.go` | `SEQ_OPS` (:3007), `SeqHead` (:3018), `NoteAnchor` (:3024), `SeqItem` (:3030), `Sequence` (:3047), `Sequence::participant` (:3054), `parse_sequence` (:3070), `parse_note_anchor` (:3179), `parse_seq_message` (:3208), the sequence arm of `render` as `renderSequence` (:82-91); helpers `firstToken`/`asciiLower` (shared with later parsers) |
| `sequence_layout.go` | `note_geometry` (:3244), `layout_sequence` (:3259); `draw_seq_text` lives in grouped.go |
| `fallback.go` | `fallback` (:3506), `chunk_line` (:3576), `wrap_words` (:3601), `first_word` (:3627); `TOO_WIDE_HINT` (:3503) lives in limits.go |
| `cmd/mermaidtext/main.go` | No upstream analog — new CLI wrapper around `render` (input, width, plain output) |

## 6. Test inventory summary

Full catalog: `docs/upstream-inventory/tests.md` (covers the entire
`#[cfg(test)] mod tests` block, mermaid.rs:3634-5237: 3 helpers + 145 tests).

No test contains full golden ASCII-art blocks — every rendering assertion is
substring-contains, exact character/line counts, or relative row/column
positions on `plain_lines`. Tests are white-box (call internal parsers and
layout functions directly), so the Go tests must live in the same package.
The canonical helper `plain()` renders at **max width 120** and joins
`plain_lines` with `\n`.

Counts by feature area:

| Group | Area | Tests |
|---|---|---|
| 1 | Flowchart parsing basics | 12 |
| 2 | Labels: HTML stripping, markdown, entities | 13 |
| 3 | Label wrapping (`wrap_label`) | 7 |
| 4 | Flowchart TD/LR/BT/RL rendering & orientation | 10 |
| 5 | Rank ordering / crossing reduction | 8 |
| 6 | Edges, heads, line kinds | 12 |
| 7 | Self loops | 5 |
| 8 | Subgraphs | 10 |
| 9 | Class diagrams | 14 |
| 10 | ER diagrams | 8 |
| 11 | State diagrams | 17 |
| 12 | Sequence diagrams | 18 |
| 13 | Fallback box & width/oversize limits | 10 |
| 14 | Unicode width / sentinel invariants | 1 |
| | **Total** | **145** |

Portability classes: **144 PORTABLE** (port as-is against plain lines /
parsed structure), **1 ADAPT** (`fallback_styled_and_plain_widths_match`,
mermaid.rs:4112 — asserts Ratatui span structure; adapt to the Go port's Role
spans, the width-equality/rectangularity invariant ports directly),
**0 N/A**. Five tests are flagged "Option-cmp" in the catalog (Rust
`None < Some(_)` makes `find(a) < find(b)` silently pass when `a` is absent);
the Go harness must assert both needles are present before comparing indices.

## 7. Intentional behavioral differences

The port aims for byte-identical plain-line output. Differences are confined
to the API surface unless listed under "Discovered during porting".

### API-level (seeded)

1. **Styles → roles.** Upstream `MermaidStyles` carries five Ratatui
   `Style` values (`border`, `node_text`, `edge`, `edge_label`, `title`,
   mermaid.rs:14-21) and `MermaidArt.styled_lines` is
   `Vec<ratatui::Line<'static>>`. The Go port drops the styles parameter
   entirely: styled output is a sequence of spans tagged with a `Role` enum
   (border / node text / edge / edge label / title), and callers map roles to
   their own styling. Span *boundaries* must match upstream's class-run
   boundaries (`to_lines`, mermaid.rs:1572); the too-wide hint's
   border+italic styling (mermaid.rs:3568-3572) needs a role-level
   representation.
2. **`max_width: Option<usize>` → `Options.MaxWidth int`.** `MaxWidth <= 0`
   means unbounded (upstream `None`); any positive value is the width cap.
3. **`Option<MermaidArt>` → `(Art, ok bool)`.** `render` returns `ok = false`
   only for blank (whitespace-only) input (mermaid.rs:66-68). All other
   inputs — including every fallback mode — return `ok = true` with art.

### Discovered during porting

(Record each difference here as it is found, with the mermaid.rs anchor, the
Go behavior, and why the divergence is intentional.)

1. **Too-wide hint styling → `RoleBorder`.** Upstream renders the hint lines
   in `styles.border` plus the ITALIC modifier (mermaid.rs:3563-3572). `Role`
   carries no modifier concept, so the hint spans are tagged plain
   `RoleBorder`. Plain-line output is identical.
2. **Width backend.** `charWidth`/`stringWidth` (width.go) port the
   unicode-width crate at 0.2.0 — the exact version pinned by upstream's
   Cargo.lock — with no external dependency. `charWidth` matches
   `UnicodeWidthChar::width` (`None` → 0) for every Unicode scalar value
   via the generated tables in width_tables.go; `stringWidth` matches
   `UnicodeWidthStr::width`, whose str width is *not* a plain sum of char
   widths: it scans right-to-left with a state machine, so control chars
   count 1, `"\r\n"` counts 1, emoji ZWJ/VS16/keycap sequences cluster
   to 2, and Arabic lam-alef (and other script) ligatures narrow. The
   dumps in testdata/unicode-width-0.2.0/ (regenerated by its oracle/
   gen.sh from the pinned crate) are the parity contract, asserted
   exhaustively in width_parity_test.go, and render-level parity with the
   vendored upstream source is pinned in upstream_render_parity_test.go.
   Note upstream itself deliberately mixes levels: `wrap_label` and
   `chunk_line` sum `char_width(c).max(1)` per char while measuring whole
   words/lines with str width (mermaid.rs:2620-2627, 3576-3610); the port
   reproduces that split at the call sites.
3. **Fallback metadata fields.** `Art` adds `DiagramType`, `Fallback`, and
   `FallbackReason`, which have no upstream analog (upstream output is
   indistinguishable across unsupported/invalid/oversize). For fallback art,
   `DiagramType` is the source's first word — the same token shown in the
   frame title. Until the family parsers land, every nonblank input reports
   `FallbackUnsupported`; parsers that match a header but fail may report
   `FallbackInvalid`, a distinction upstream cannot express.
4. **Blank styled rows vs the span/plain invariant.** Upstream `to_lines`
   (mermaid.rs:1572) emits a full-width styled line of spaces for an
   all-blank row while the plain line trims to `""`. The Go API invariant
   requires concatenated span text to equal the plain line, so `canvasArt`
   (layout.go) empties the styled line of every row whose plain line is `""`
   when canvas output surfaces through `Art`; `layoutSequence`
   (sequence_layout.go) applies the same emptying for sequence art
   (exercised by `TestSequenceGoldenParticipantsOnly`). `canvas.toLines`
   itself still mirrors upstream. Plain-line output is unaffected; only
   spans of pure spaces on otherwise blank rows disappear.
5. **Parse failures decline instead of reporting `FallbackInvalid`.**
   Upstream parsers returning `None` — bad header, statement failure, or a
   cap overflow — make `render` fall through to the next parsers and then
   the framed fallback (mermaid.rs:70-92). `renderFlowchart` and
   `renderSequence` mirror this exactly by returning matched=false for
   every parse failure, so invalid input reports `FallbackUnsupported`.
   `FallbackInvalid` is reserved for parsers that choose to report the
   header-matched-but-failed distinction; none do currently, keeping
   dispatch behavior byte-identical to upstream.
6. **`DiagramType` on success names the family.** Successful renders
   report `"flowchart"` (for both `graph` and `flowchart` headers),
   `"stateDiagram"` (for both `stateDiagram` and `stateDiagram-v2`
   headers), `"classDiagram"`, `"erDiagram"`, or `"sequenceDiagram"`;
   fallback art keeps reporting the source's first word as written.
   Upstream has no analog field.
7. **Saturating multiplication for the cell cap.** Upstream compares
   `canvas_w.saturating_mul(canvas_h) > MAX_CANVAS_CELLS`
   (mermaid.rs:3372). The Go port uses the overflow-free equivalent
   `canvasW > maxCanvasCells/canvasH`, which decides identically for all
   positive operands without needing saturation.
8. **Duplicate primitives from parallel porting (resolved).** The sequence
   slice temporarily defined `shape`/`shapeRect`/`shapeRound`/
   `shapeDiamond` (mermaid.rs:95), `placed` (mermaid.rs:1719), `drawBox`
   (mermaid.rs:2710), `drawSeqText` (mermaid.rs:3488), and `satSub`/
   `divCeil` in sequence_layout.go while the flowchart slice ported their
   mapped owners in a parallel worktree. At merge the flowchart copies
   (graph.go/layout.go/grouped.go) became canonical, the sequence copies
   were deleted, and the sequence golden tests re-ran green against the
   canonical copies as an equivalence check.
9. **Invalid UTF-8 input → U+FFFD replacement.** Upstream receives Rust
   `&str`, which is valid UTF-8 by construction, so this input class cannot
   exist upstream. Go strings can carry arbitrary bytes; `Render` replaces
   invalid sequences with U+FFFD before parsing (art.go) so all output lines
   are valid UTF-8, as the port's fuzz contract requires. Valid sources are
   never altered.
10. **`char_byte` folded into the relation scan.** Upstream resolves each
    scan position with `char_byte` (mermaid.rs:1159), an O(n) walk per
    position that makes `parse_class_relation` quadratic on long statements.
    `parseClassRelation` (parse_class.go) tracks the byte offset alongside
    the rune position instead — the same positions are tested against the
    same operators in the same order, so accepted/rejected statements and
    all outputs are identical.
11. **`ClassInfo.annotation: Option<String>` → string + bool.**
    `classInfo` (parse_class.go) carries `annotation string` plus
    `hasAnnotation bool` so the empty annotation `<<>>` stays
    distinguishable from an absent one, exactly matching upstream's
    Option semantics (an empty annotation still renders a `«»` title
    line, mermaid.rs:1364).
12. **Literal `\n` escapes in boxed labels are line breaks.** Upstream
    renders the two characters (its own test at mermaid.rs:3766 embeds `\n`
    in labels and expects no break) and strips `<br>` to a space, so it has
    no multi-line label mechanism at all. Following Mermaid.js semantics,
    `wrapLabel` (labels.go) splits on the two-character sequence `\n` before
    word-wrapping; each segment wraps independently and the `MAX_LINES` cap
    with its ellipsis applies to the total. Box sizing follows the rendered
    rows, so escapes no longer inflate widths. Parse-level label strings are
    unchanged (the escape survives in `Node.label`); only rendering splits.
    Repo issue #1; `<br>` → space stays upstream-faithful.
