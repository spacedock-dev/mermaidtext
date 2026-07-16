# Upstream inventory: `mod tests` (mermaid.rs:3634-5237)

Source: `/Users/clkao/git/spacedock-research/mermaidtext/upstream/mermaid.rs`, xai-org/grok-build @ b189869.
This section is the entire `#[cfg(test)] mod tests` block: 3 helper functions and 145 `#[test]`
functions. It is the parity contract for the Go port: every PORTABLE test below must pass
byte-for-byte against the Go implementation's plain-line output.

## General facts that shape the whole catalog

- **No test contains full golden ASCII-art blocks.** Every rendering assertion is a
  substring-contains, exact character count, exact line count, or relative row/column
  position check on `plain_lines`. There is no verbatim multi-line golden art anywhere
  in the suite.
- **White-box access:** tests call internal functions directly — `parse_graph`, `parse_state`,
  `parse_class`, `parse_er`, `parse_er_op`, `parse_sequence`, `push_member`,
  `push_er_attribute`, `decode_html_entities`, `wrap_label`, `compute_ranks`, `order_ranks`,
  `count_crossings` — and internal types/fields: `Graph{nodes, edges, index, groups}`,
  `Node{label, shape}`, `Edge{from, to, label, head_to, head_from, line}`,
  `Head::{None,Arrow,Circle,Cross,Triangle}`, `LineKind::{Solid,Dotted,Thick}`,
  `Shape::Diamond`, `Dir::Right`, `SeqItem::{Message,Note,Divider}`, `ClassInfo::default()`
  with an `attrs: Vec<String>` field. The Go test file must live in the same package.
- **Constants referenced by tests** (defined at mermaid.rs:29-48): `WRAP_WIDTH = 24`
  (mermaid.rs:35), `MAX_LINES = 4` (mermaid.rs:36),
  `LABEL_BREAK_CHARS = ['_', '-', '.', '/']` (mermaid.rs:41), `CONT = '\u{0}'` (NUL sentinel,
  mermaid.rs:43). Caps probed indirectly: `MAX_NODES = 128`, `MAX_EDGES = 512`,
  `MAX_GROUP_DEPTH = 6` (mermaid.rs:44-47).
- **Width measurement:** tests call `.width()` from the `unicode-width` crate
  (`UnicodeWidthStr`) on plain lines. The Go harness needs a display-width helper with
  identical semantics (CJK wide = 2; the renderer's own `char_width` at mermaid.rs:50 maps
  unmeasurable/control chars to 0).
- **Rust `Option<usize>` comparison quirk:** several tests compare `str::find` results
  directly (`line.find("third") < line.find("first")`). In Rust `None < Some(_)`, so a
  missing left needle would silently pass. The Go harness should assert both needles are
  present and compare indices; noting this here so the port does not accidentally weaken
  or (conversely) tighten these tests. Affected tests are flagged "Option-cmp" below.
- Classification key: **PORTABLE** = asserts plain lines / parsed structure, port as-is;
  **ADAPT** = asserts Ratatui `Line`/`Span` structure, adapt to the Go port's Role spans;
  **N/A** = Rust-internal only. Only one test is ADAPT; none are N/A.

## Test helpers

### `styles()` (mermaid.rs:3638)
Returns `MermaidStyles` with all five fields (`border`, `node_text`, `edge`, `edge_label`,
`title`; struct at mermaid.rs:15) set to `Style::default()`. In the Go port with Role spans
this becomes whatever zero-value style/role config `render` takes; no test asserts style
*values*, so the helper only needs to satisfy the signature.

### `plain(src) -> String` (mermaid.rs:3649)
`render(src, &styles(), Some(120)).unwrap().plain_lines.join("\n")`. **The canonical
render-to-string helper: max width 120, plain lines joined with `\n`, panics if render
returns `None`.** The Go harness must mirror this exactly (same width 120) because many
layout assertions (line counts, lane widths, fallback triggers) depend on the width.

### `ordered_ranks(src) -> (Graph, Vec<usize>, Vec<Vec<usize>>)` (mermaid.rs:4257)
Parses with `parse_graph`, runs `compute_ranks`, buckets node indices into
`by_rank[rank] = [node_idx...]` **in ascending node-index order** (iteration over
`ranks.iter().enumerate()`), then calls `order_ranks(&mut by_rank, &g.edges, &ranks)` and
returns all three. Used by the crossing-reduction unit tests; the initial bucket order
(node insertion order) is the tie-break baseline that `order_ranks` must preserve when
already crossing-free.

---

## Group 1: Flowchart parsing basics

### `parses_nodes_edges_and_direction` (mermaid.rs:3656) — PORTABLE
Input: `flowchart LR\n  A[Start] --> B[End]`
Asserts: 2 nodes, 1 edge, `nodes[0].label == "Start"`, `nodes[1].label == "End"`,
`g.dir == Dir::Right`. Node order = declaration order.

### `non_flowchart_returns_none_from_parse` (mermaid.rs:3666) — PORTABLE
Input: `sequenceDiagram\n  A->>B: hi` fed to `parse_graph`.
Asserts: `parse_graph` returns `None` (Go: nil/false). Flowchart parser must reject other
diagram headers.

### `inline_label_with_x_or_o_letters` (mermaid.rs:3917) — PORTABLE
Input: `graph TD\n A -- no exit --> B`
Asserts: 2 nodes, 1 edge, edge label exactly `"no exit"`. Guard: the trailing `o`/`x` in an
inline label must not be consumed as circle/cross edge markers.

### `inline_o_word_label_still_parses_as_label` (mermaid.rs:5181) — PORTABLE
Input: `graph TD\n A -- or else --> B`
Asserts: 2 nodes; edge label exactly `"or else"`. Same guard with a label *starting* with `o`.

### `semicolon_and_comment_survive_inside_quoted_label` (mermaid.rs:4232) — PORTABLE
Input: `graph TD\n A["wait; 50%% done"] --> B`
Asserts: 2 nodes; `nodes[0].label == "wait; 50%% done"`. Neither the `;` statement
separator nor the `%%` comment marker applies inside quotes; `%%` is kept literally.

### `comment_outside_quotes_is_stripped` (mermaid.rs:4239) — PORTABLE
Input: `graph TD %% main flow\n A --> B %% trailing\n %% full line\n`
Asserts: 2 nodes, 1 edge. Header-line comments, trailing comments, and full-line comments
are all stripped.

### `quoted_label_with_inner_brackets_is_one_node` (mermaid.rs:3827) — PORTABLE
Input: `flowchart TD\n  IDs["<b>Token IDs</b><br/>[ 464, 3797 ]<br/><i>indices</i>"]`
Asserts: exactly 1 node, 0 edges, label `"Token IDs [ 464, 3797 ] indices"`.
Inner `[` `]` inside a quoted label must not split the node; `<br/>` becomes one space;
b/i tags stripped.

### `unquoted_label_with_embedded_quote_closes_at_bracket` (mermaid.rs:3838) — PORTABLE
Input: `flowchart TD\n  A[5" pipe] --> B[24" display]`
Asserts: 2 nodes, 1 edge, labels exactly `5" pipe` and `24" display`. An unquoted label
containing a stray `"` still closes at `]`; the quote survives literally.

### `quoted_label_with_inner_parens_is_one_node` (mermaid.rs:3847) — PORTABLE
Input: `flowchart TD\n  A["Tokenizer (BPE / WordPiece)"] --> B[Done]`
Asserts: 2 nodes, 1 edge, `nodes[0].label == "Tokenizer (BPE / WordPiece)"`.

### `fan_out_creates_cross_product_edges` (mermaid.rs:4732) — PORTABLE
Input: `graph TD\n A & B --> C & D`
Asserts: 4 nodes; 4 edges forming the full cross product A→C, A→D, B→C, B→D (checked via
`g.index`). Render of the same source has exactly **2** `▼` characters (merged heads at C
and D).

### `fan_out_in_chain` (mermaid.rs:4744) — PORTABLE
Input: `graph LR\n A & B --> C --> D`
Asserts: 3 edges (A→C, B→C, C→D).

### `fan_out_with_reversed_arrow` (mermaid.rs:4750) — PORTABLE
Input: `graph TD\n A & B <-- C`
Asserts: 2 edges, **all** with `from == idx("C")` (reversal applies to the fan-out list),
all `head_to == Head::Arrow`.

---

## Group 2: Labels — HTML stripping, markdown strings, entities

### `html_tags_are_stripped_from_labels` (mermaid.rs:3671) — PORTABLE
Input: `flowchart TD\n  A["<b>Bold</b> and <i>italic</i>"] --> B`
Asserts: `nodes[0].label == "Bold and italic"`.

### `br_tag_becomes_a_space` (mermaid.rs:3677) — PORTABLE
Input: `flowchart TD\n  A["Line1<br/>Line2<br>Line3"]`
Asserts: label `"Line1 Line2 Line3"` — both `<br/>` and `<br>` become exactly one space.

### `markdown_string_strips_bold_italic_and_code` (mermaid.rs:3683) — PORTABLE
Input:
```
flowchart TD
  A["`**Start** here`"] --> B["`Save to **database**`"]
  B --> C["`**Done!**`"]
```
Asserts: labels `"Start here"`, `"Save to database"`, `"Done!"`. Markdown-string labels
(backtick-wrapped inside quotes) have `**bold**` markers stripped.

### `markdown_string_preserves_snake_case_and_strips_inline_code` (mermaid.rs:3694) — PORTABLE
Input: `` flowchart TD\n  A["`_italic_ uses `vocab_size` with __all__`"] ``
Asserts: label `"italic uses vocab_size with all"`. Leading/trailing `_`/`__` emphasis is
stripped, inner-word underscores (`vocab_size`) are preserved, inline-code backticks are
stripped.

### `markdown_string_edge_label_is_stripped` (mermaid.rs:3701) — PORTABLE
Input: `` flowchart TD\n  A -->|"`**yes**`"| B\n  A -->|"`__no__`"| C ``
Asserts: edge labels `Some("yes")` and `Some("no")` — markdown stripping applies to edge
labels too.

### `plain_label_keeps_literal_text_and_underscores` (mermaid.rs:3709) — PORTABLE
Input: `flowchart TD\n  A["[ 464, 3797 ] seq_len d_model"]`
Asserts: label kept verbatim: `"[ 464, 3797 ] seq_len d_model"`. **No** markdown stripping
without the backtick wrapper — brackets, underscores, everything survives.

### `code_and_span_tags_are_stripped` (mermaid.rs:3717) — PORTABLE
Input (note the *literal* `\"` escapes in the mermaid text — the label contains
backslash-escaped quotes): `flowchart TD\n  A["<code>vocab_size</code> <span style=\"color:red\">x</span>"]`
Asserts: label `"vocab_size x"`. `<code>` and `<span ...>` (with attributes) tags stripped.

### `bare_angle_brackets_are_kept` (mermaid.rs:3726) — PORTABLE
Input: `flowchart TD\n  A["a < b and c > d"]`
Asserts: label `"a < b and c > d"` — comparison operators are not treated as tags.

### `generic_types_are_not_stripped_as_html` (mermaid.rs:3732) — PORTABLE
Input: `flowchart TD\n  A["Returns Vec<String>"] --> B["Option<i32> for <id>"]`
Asserts: labels `"Returns Vec<String>"` and `"Option<i32> for <id>"`. Only a known set of
HTML formatting tags (b/i/code/span/... and `<br>`) is stripped; `<String>`, `<i32>`,
`<id>` survive.

### `decode_html_entities_covers_named_numeric_and_double_escape` (mermaid.rs:3745) — PORTABLE
Direct unit test of `decode_html_entities` (mermaid.rs:497). Exact cases:
- `"&lt;a&gt; &amp; &quot;x&quot; &apos;y&apos;"` → `<a> & "x" 'y'`
- `"it&#39;s &#60;ok&#62;"` → `it's <ok>`
- `"&#x3c;tag&#X3E; &#x27;q&#x27;"` → `<tag> 'q'` (hex, case-insensitive `x`/`X` and digit case)
- `"&amp;lt;"` → `&lt;` — **single-pass decode**: `&amp;` decodes to `&`, and the result is
  never re-scanned (must not yield `<`).
- `"a &foo; b & c"` → unchanged (unknown named entity and bare `&` kept literally).
- `"a&#27;b&#0;c"` → unchanged and `"x&#x1b;y"` → unchanged — **control characters never
  decode** (NUL would collide with the CONT sentinel; ESC would inject ANSI).

### `entity_escaped_flowchart_label_decodes_in_box_art` (mermaid.rs:3764) — PORTABLE
Input (the `\n` inside the first label is the *two literal characters* backslash-n, not a
newline):
```
flowchart LR
  YAML["models-config/&lt;model&gt;/&lt;env&gt;.yaml\nenterprise_api_config:"]
  PY["model_config_map.py\nlanguage_model_dict_to_proto()"]
  YAML --> PY
```
Asserts: parsed label contains `models-config/<model>/<env>.yaml`; rendered art contains
`<model>` and `<env>`; rendered art contains no `&lt;` and no `&gt;`.

### `direct_push_sinks_decode_entities` (mermaid.rs:3780) — PORTABLE (multi-part)
Verifies entity decoding at every label sink that only receives quoted text (because
unquoted `;` from an entity would be split as a statement separator):
1. `parse_state` on
   `stateDiagram-v2\n  state "work &lt;job&gt;" as J\n  Idle --> Run: "on &lt;go&gt;"\n  Run: "d &lt;e&gt;"`
   — some node label contains `work <job>`, some node label contains `d <e>`, some edge
   label contains `on <go>`; no node label contains `&lt;` and no edge label contains `&lt;`.
2. `parse_class` on `classDiagram\n  A --> B : "uses &lt;X&gt;"` — some edge label
   contains `uses <X>` and not `&lt;`.
3. `parse_sequence` on
   `sequenceDiagram\n  A->>B: "call &lt;svc&gt;"\n  Note over A,B: "memo &lt;o&gt;"\n  alt "c &lt;x&gt;"\n    A->>B: ok\n  end`
   — a `SeqItem::Message` whose `text` contains `call <svc>` (and not `&lt;`); a
   `SeqItem::Note` whose `text` contains `memo <o>`; a `SeqItem::Divider` whose `text`
   contains `c <x>`.
4. `push_member(&mut ClassInfo::default(), "+run &lt;R&gt;")` → `attrs == ["+run <R>"]`.
5. `push_er_attribute(&mut ClassInfo::default(), "string &lt;pk&gt;")` → `attrs == ["string <pk>"]`.
The Go port must expose `push_member`/`push_er_attribute` equivalents package-internally.

### `diagram_with_html_labels_renders_without_tag_artifacts` (mermaid.rs:3856) — PORTABLE
Input: `flowchart TD\n  IDs["<b>3. Token IDs</b><br/>[ 464, 3797 ]<br/><i>indices</i>"] --> Out["<b>done</b>"]`
Asserts on rendered art: no `<b>` substring, no `</` substring, no `br/` substring;
contains `Token IDs`.

---

## Group 3: Label wrapping (`wrap_label`, mermaid.rs:2620)

### `long_label_wraps_without_truncation` (mermaid.rs:3950) — PORTABLE
Input: `graph TD\n A[Check if the user has permission to access resource] --> B[Done]`
Asserts: art contains `permission` and `resource`; art contains **no** `…` (U+2026) —
a label of this length wraps and is never truncated.

### `very_long_label_truncates_after_max_lines` (mermaid.rs:3959) — PORTABLE
Input: `graph TD\n A[<"alpha " x40, trimmed>] --> B[x]` (i.e. `"alpha ".repeat(40).trim()`
— 40 repetitions of the word `alpha`).
Asserts: art contains `…` — content past MAX_LINES (4) wrapped lines is truncated with a
single ellipsis character.

### `wrap_label_breaks_long_identifier_on_boundary` (mermaid.rs:3966) — PORTABLE
Unit: `wrap_label("mark_filter_restore_context", WRAP_WIDTH=24, MAX_LINES=4)`.
Asserts: `lines[0]` ends with `'_'`; every line except the last ends with one of
`LABEL_BREAK_CHARS` (`_ - . /`); `lines.concat() == "mark_filter_restore_context"`
(lossless — break chars are kept at end-of-line, nothing dropped/inserted).

### `wrap_label_token_without_break_char_falls_back_per_char` (mermaid.rs:3985) — PORTABLE
Unit: `wrap_label("a"x40, 24, 4)`.
Asserts: at least 2 lines (hard per-char break); `lines.concat()` equals the input
(40 cols ≤ 4*24, so lossless).

### `flowchart_long_identifier_breaks_on_boundary_not_mid_segment` (mermaid.rs:3995) — PORTABLE
Input: `graph TD\n A[mark_filter_restore_context] --> B[Done]`
Asserts: art contains `mark_filter_restore_` and `context` (the wrap pieces appear in
the box).

### `wrap_label_mixed_boundary_then_no_boundary_tail` (mermaid.rs:4005) — PORTABLE
Unit: `wrap_label("ab_" + "c"x40, 24, 4)`.
Asserts: `lines[0]` ends with `'_'` (boundary taken first); at least one later line
contains **no** break char (per-char fallback for the tail); concat is lossless
(43 cols < 96).

### `wrap_label_boundary_breaking_still_truncates_at_max_lines` (mermaid.rs:4023) — PORTABLE
Unit: `wrap_label(["segment"; 20].join("_"), 24, 4)` — a 159-col identifier.
Asserts: result has exactly `MAX_LINES` (4) lines; last line ends with `…`.

---

## Group 4: Flowchart TD/LR/BT/RL rendering & orientation

### `ranks_ignore_back_edges` (mermaid.rs:3866) — PORTABLE
Input: `graph TD\n A-->B\n B-->C\n C-->A` fed to `parse_graph` + `compute_ranks`.
Asserts: rank(A)=0, rank(B)=1, rank(C)=2 — the cycle-closing edge does not perturb ranks.

### `td_render_has_boxes_labels_and_arrow` (mermaid.rs:3876) — PORTABLE
Input: `graph TD\n A[Start] --> B[End]`
Asserts: contains `Start`, `End`, (`┌` or `╭`), and `▼`.

### `edge_label_is_rendered` (mermaid.rs:3885) — PORTABLE
Input: `graph TD\n A-->|yes| B` — art contains `yes`.

### `lr_is_shorter_than_td_for_a_chain` (mermaid.rs:3891) — PORTABLE
Renders `graph TD\n A --> B --> C --> D` and `flowchart LR\n A --> B --> C --> D`
(both width 120) and compares `plain_lines.len()`: LR count strictly < TD count.

### `bt_flips_orientation` (mermaid.rs:4036) — PORTABLE
Input: `flowchart BT\n A[first] --> B[second] --> C[third]`
Asserts: first line-index containing `third` < first line-index containing `first`
(edge target renders above source).

### `rl_flips_orientation` (mermaid.rs:4047) — PORTABLE, Option-cmp
Input: `flowchart RL\n A[first] --> B[second] --> C[third]`
Asserts: on the line containing `first`, `find("third") < find("first")` (`third` is left
of `first` on the same row — LR flowcharts put all nodes on one label row).

### `chain_edges_are_straight` (mermaid.rs:4067) — PORTABLE
Input: `graph TD\n A[aaaa] --> B[b] --> C[cccccccc]`
Asserts per line: not (contains `└` AND contains `┐`) — a straight chain never jogs even
when box widths differ (centers aligned).

### `deep_chain_within_caps_renders` (mermaid.rs:4099) — PORTABLE
Input: 100 statements ` N{i} --> N{i+1}` (i=0..99) under `graph TD`, rendered at **width
200** (direct `render` call, not `plain`).
Asserts: output contains `N0`, `N100`, and `▼`.

### `merge_has_single_arrowhead` (mermaid.rs:3942) — PORTABLE
Input: `graph TD\n A[aaa] --> D[ddddddd]\n B[bb] --> D\n C[ccccc] --> D`
Asserts: exactly **1** `▼` in the whole art (merged edges share one arrowhead); no `▼▼`
substring.

### `skip_edge_routes_around_intermediate_boxes` (mermaid.rs:4247) — PORTABLE
Input: `graph TD\n A --> B\n B --> C\n A --> C`
Asserts: no `┼` anywhere (the skip edge must not cross box borders); contains `◄` (the
rank-skipping edge enters its target horizontally from a side lane).

---

## Group 5: Rank ordering / crossing reduction (unit + rendered)

### `order_ranks_removes_avoidable_crossing` (mermaid.rs:4269) — PORTABLE
Via `ordered_ranks("graph TD\n C[ccc]\n D[ddd]\n A --> D\n B --> C")`: builds `pos[]`
from the ordered rows.
Asserts: `count_crossings(&g.edges, &ranks, &pos) == 0`; `pos[D] < pos[C]` (child D moves
left under its parent A which was declared first among the sources... precisely: D follows
parent A leftward).

### `order_ranks_keeps_crossing_free_order` (mermaid.rs:4283) — PORTABLE
Via `ordered_ranks("graph TD\n A --> C\n B --> D")`.
Asserts: `by_rank[0] == [idx(A), idx(B)]` and `by_rank[1] == [idx(C), idx(D)]` **exactly**
— when the initial (node-insertion-order) layout is already crossing-free, `order_ranks`
must not permute it (stability/tie-break contract); crossings == 0.

### `crossing_edges_render_untangled` (mermaid.rs:4298) — PORTABLE, Option-cmp
Input: `graph TD\n C[ccc]\n D[ddd]\n A --> D\n B --> C`
Asserts: on the single row containing both `ccc` and `ddd`, `find("ddd") < find("ccc")`;
no `┼` anywhere.

### `three_layer_weave_untangles` (mermaid.rs:4312) — PORTABLE
Via `ordered_ranks("graph TD\n X[x]\n Y[y]\n A --> Y\n B --> X\n X --> Q\n Y --> P\n P[p]\n Q[q]")`.
Asserts: crossings == 0 (both the middle and bottom layers reorder).

### `unavoidable_crossing_gets_separate_bus_rows` (mermaid.rs:4330) — PORTABLE
Inputs: crossing = `graph TD\n A --> D[ddd]\n A --> C[ccc]\n B --> C\n B --> D`;
parallel = `graph TD\n A --> C[ccc]\n B --> D[ddd]`.
Asserts: crossing art contains `┼` (a genuine wire crossing renders as such);
`crossing.lines().count() == parallel.lines().count() + 1` (**exactly one** extra bus
row); crossing art has exactly **2** `▼`.

### `fan_out_keeps_single_bus_row` (mermaid.rs:4347) — PORTABLE
Inputs: `graph TD\n A --> C[ccc]\n A --> D[ddd]` vs baseline `graph TD\n A --> C[ccc]`.
Asserts: identical total line counts (shared-source jogs use one bus row); no `┼`.

### `shared_target_back_edges_share_one_lane` (mermaid.rs:4359) — PORTABLE
Inputs: two = `graph TD\n A --> B\n B --> C\n B --> A\n C --> A`;
one = `graph TD\n A --> B\n B --> C\n C --> A`.
Asserts: max line width (`.width()`) equal between the two renders (back edges B→A and
C→A share one lane because they share target A); `two` contains exactly **1** `◄`.

### `distinct_back_edges_get_separate_lanes` (mermaid.rs:4371) — PORTABLE, Option-cmp
Inputs: split = `graph TD\n A --> B\n B --> C\n B --> A\n C --> B`;
single = `graph TD\n A --> B\n B --> C\n C --> B`.
Asserts: split has exactly **2** `◄`; split max line width > single max line width
(different-target overlapping back edges claim a second lane).

---

## Group 6: Edges, heads, line kinds

### `undirected_piped_label_has_no_arrowhead` (mermaid.rs:4057) — PORTABLE
Input: `graph TD\n A ---|maybe| B` — contains `maybe`; contains **no** `▼`.

### `bidirectional_link_draws_both_arrowheads` (mermaid.rs:4209) — PORTABLE
`flowchart LR\n A <--> B` contains both `◄` and `▶`;
`graph TD\n A <--> B` contains both `▲` and `▼`.

### `reversed_arrow_swaps_edge_direction` (mermaid.rs:4217) — PORTABLE
Input: `graph TD\n A <-- B`.
Parse asserts: 1 edge with `from == idx(B)`, `to == idx(A)`, `head_to == Head::Arrow`,
`head_from == Head::None` — `<--` is stored as a normal forward edge B→A.
Render asserts: first row containing `B` is above first row containing `A`.

### `circle_and_cross_endings_create_no_phantom_nodes` (mermaid.rs:4759) — PORTABLE
Input: `graph TD\n A --o B\n C --x D`.
Asserts: 4 nodes; `index` has no key `"o"` and no key `"x"`; `edges[0].head_to ==
Head::Circle`, `edges[1].head_to == Head::Cross`. Render of `graph TD\n A --o B` contains
the ASCII letter `o` (the circle head glyph is lowercase `o`).

### `left_endings_decorate_without_reversing` (mermaid.rs:4771) — PORTABLE
Input: `graph TD\n A o-- B\n C x-- D`.
Asserts: edge0 from A to B (no reversal); `edges[0].head_from == Head::Circle`,
`edges[1].head_from == Head::Cross`, `edges[0].head_to == Head::None`.

### `reversed_arrow_with_end_marker_swaps_direction` (mermaid.rs:4782) — PORTABLE
Input: `graph TD\n A <--o B\n C <--x D`.
Asserts: edge0 = B→A with `head_to == Arrow`, `head_from == Circle`; edge1 = D→C with
`head_from == Cross`. Render of `graph TD\n A <--o B`: row(B) < row(A).

### `both_end_markers_parse` (mermaid.rs:4802) — PORTABLE
Input: `graph TD\n A o--o B\n C x--x D`.
Asserts: edge0 head_from/head_to both Circle; edge1 both Cross; 4 nodes.

### `dotted_and_thick_lines_render_distinctly` (mermaid.rs:4812) — PORTABLE
`graph TD\n A -.-> B` contains `╎` (dotted vertical);
`graph TD\n A ==> B` contains `┃` (thick vertical);
`graph TD\n A --> B` contains neither `╎` nor `┃`.

### `dotted_label_form_renders_dashed` (mermaid.rs:4825) — PORTABLE
Input: `graph LR\n A -. maybe .-> B` — contains `╌` (dotted horizontal) and `maybe`.

### `thick_jog_uses_thick_corners` (mermaid.rs:4832) — PORTABLE
Input: `graph TD\n A[aaaaaaa] ==> B\n A ==> C[ccccccc]`
Asserts: contains at least one of `┏`, `┓`, `┳` (thick jog corners/tee).

### `mixed_solid_and_dotted_bus_stays_light` (mermaid.rs:5130) — PORTABLE
Input: `graph TD\n A --> C\n B -.-> C`
Asserts: contains `╌` (dotted branch), `─` (solid branch), and `┬` (the shared merge cell
uses the **light** tee, never a dotted/thick variant).

### `box_borders_stay_light_next_to_styled_edges` (mermaid.rs:5138) — PORTABLE
Input: `graph TD\n A ==> B`
Asserts: contains `┌` and `└`; contains **no** `┏` — thick edge styling must not bleed
into node box borders.

---

## Group 7: Self loops

### `self_loop_renders_below_box` (mermaid.rs:5145) — PORTABLE
Input: `graph TD\n A --> A` — contains `╰` and `╯` (rounded loop below the box) and `▲`
(the loop re-enters the box bottom pointing up).

### `self_loop_label_renders` (mermaid.rs:5152) — PORTABLE
Input: `graph TD\n A -->|again| A` — contains `again`.

### `self_loop_coexists_with_forward_edge` (mermaid.rs:5158) — PORTABLE
Input: `graph TD\n A --> A\n A --> B` — contains `▲`, `▼`, `B`; no `┼`.

### `self_loop_flips_with_bt` (mermaid.rs:5167) — PORTABLE
Input: `flowchart BT\n A --> A\n A --> B` — contains `▼` (flipped loop head points down)
and (`╭` or `╮`) (loop drawn above the box).

### `self_loop_in_lr` (mermaid.rs:5174) — PORTABLE
Input: `flowchart LR\n A --> A\n A --> B` — contains `▲` (loop below box in LR too) and
`▶`.

---

## Group 8: Subgraphs

### `subgraph_renders_titled_frame` (mermaid.rs:4617) — PORTABLE
Input:
```
graph TD
 S[Start] --> one
 subgraph one [Group One]
 A --> B
 end
 one --> E[End]
```
Asserts: contains ` Group One ` (title padded by single spaces, embedded in the frame
border); line order: title row < row containing `│ A │` < row containing `│ B │` ≤ last
row whose `trim_start()` starts with `└` (group frames use square corners); contains
`Start` and `End`; exactly **3** `▼` (S→frame, A→B inside, frame→E).

### `subgraph_edge_between_groups` (mermaid.rs:4636) — PORTABLE
Input:
```
graph TD
 subgraph api [API]
 A1 --> A2
 end
 subgraph db [Storage]
 B1
 end
 api --> db
```
Asserts: contains ` API ` and ` Storage `; first row containing `API` is above first row
containing `Storage` (frame-to-frame edge ranks the frames).

### `subgraph_nested_frames` (mermaid.rs:4649) — PORTABLE
Input:
```
graph TD
 subgraph outer [Outer]
 subgraph inner [Inner]
 X --> Y
 end
 W --> X
 end
 S --> outer
```
Asserts: contains ` Outer ` and ` Inner `; `Outer` title row above `Inner` title row.

### `subgraph_cross_member_edge_attaches_to_frame` (mermaid.rs:4662) — PORTABLE, Option-cmp
Input: `graph LR\n S --> A\n subgraph g [Workers]\n A --> B\n end\n B --> T`
Asserts: contains ` Workers `; contains `S` and `T`; exactly **3** `▶`; on the row
containing `│ A ├`, `find('S') < find('A')` — **A stays outside the group** because A was
first defined (used) before the subgraph block: first definition wins group membership.

### `subgraph_id_referenced_before_declaration` (mermaid.rs:4675) — PORTABLE
Input: `graph TD\n X --> two\n subgraph two\n C --> D\n end`
Asserts: `g.groups.len() == 1`; render contains ` two ` (an id-only subgraph is titled by
its id) and `│ C │`.

### `subgraph_quoted_and_plain_titles` (mermaid.rs:4684) — PORTABLE
Three renders:
- `graph TD\n subgraph "My Stuff"\n A\n end\n S --> A` contains ` My Stuff `;
- `graph TD\n subgraph batch jobs\n B\n end\n S --> B` contains ` batch jobs ` (unquoted
  multi-word title);
- `graph TD\n subgraph "a &lt;b&gt;"\n C\n end\n S --> C` contains `a <b>` and no `&lt;`
  (entities decode in subgraph titles).

### `subgraph_empty_is_dropped` (mermaid.rs:4694) — PORTABLE
Input: `graph TD\n subgraph ghost\n end\n A --> B`
Asserts: art does **not** contain `ghost`; contains `▼` (rest renders normally).

### `subgraph_bt_flips_frame_and_contents` (mermaid.rs:4701) — PORTABLE
Input: `flowchart BT\n S --> one\n subgraph one [Up]\n A --> B\n end`
Asserts: contains ` Up `; row of `│ B │` < row of `│ A │` (contents flip); row of ` Up ` <
row of `S` (frame renders above its edge source); contains `▲`.

### `subgraph_depth_over_cap_falls_back` (mermaid.rs:4712) — PORTABLE
Input: 8 nested `subgraph g{i}` wrappers around `A --> B`, then 8 `end`s.
Asserts: fallback (`mermaid: graph` present). Cap is `MAX_GROUP_DEPTH = 6`.

### `subgraph_groupless_path_unchanged` (mermaid.rs:4726) — PORTABLE
`parse_graph("graph TD\n A --> B")` → `g.groups.is_empty()`.

---

## Group 9: Class diagrams

### `class_renders_compartments` (mermaid.rs:4401) — PORTABLE
Input: `classDiagram\n class Animal {\n +int age\n +isMammal() bool\n }\n Animal <|-- Duck`
Asserts: contains `Animal`, `+int age`, `+isMammal() bool`; contains `├` **and** `┤`
(compartment separator rules attach to both borders); row order: class name row < attr
row < method row (attrs compartment above methods compartment).

### `class_inheritance_triangle_at_parent` (mermaid.rs:4423) — PORTABLE
Input: `classDiagram\n Animal <|-- Duck\n Animal <|-- Fish`
Asserts: contains `△` (hollow triangle); `Animal` row < `Duck` row (parent above child);
the `△` row satisfies `animal_row <= tri_row < duck_row` (triangle sits at the parent
end of the edge).

### `class_realization_is_dotted_triangle` (mermaid.rs:4438) — PORTABLE
Input: `classDiagram\n IShape <|.. Circle`
Parse asserts: `edges[0].head_from == Head::Triangle`, `edges[0].line == LineKind::Dotted`
(edge stored parent→child with the triangle on the *from* end).
Render asserts: contains `╎` or `╌`.

### `class_composition_and_aggregation_diamonds` (mermaid.rs:4447) — PORTABLE
Input: `classDiagram\n Car *-- Engine\n Pond o-- Duck`
Asserts: contains `◆` (composition, filled) and `◇` (aggregation, open).

### `class_dependency_dotted_arrow` (mermaid.rs:4454) — PORTABLE
`parse_class("classDiagram\n A ..> B")`: `edges[0].head_to == Head::Arrow`,
`line == LineKind::Dotted`.

### `class_colon_members_merge_with_block` (mermaid.rs:4461) — PORTABLE
Input: `classDiagram\n class Duck {\n +swim()\n }\n Duck : +String beakColor\n S --> Duck`
Asserts: contains both `+swim()` and `+String beakColor` (colon-form member appends to the
same class as the block form).

### `class_annotation_renders_guillemets` (mermaid.rs:4470) — PORTABLE
Input: `classDiagram\n <<interface>> Shape\n Shape <|.. Circle`
Asserts: contains `«interface»` (guillemet characters U+00AB/U+00BB).

### `class_generics_display_as_angle_brackets` (mermaid.rs:4476) — PORTABLE
Input: `classDiagram\n Shape~T~ : +area() T\n S --> Shape~T~`
Asserts: contains `Shape<T>`; contains **no** `~` anywhere.

### `class_cardinalities_fold_into_label` (mermaid.rs:4483) — PORTABLE
Input: `classDiagram\n Student "many" --> "1" School : attends`
Asserts: contains `many attends 1` — folding order is
`<from-card> <label> <to-card>` joined by single spaces.

### `class_from_end_head_survives_fan_out_jog` (mermaid.rs:4489) — PORTABLE
Input: `classDiagram\n Animal <|-- Duck\n Animal <|-- Fish\n Animal <|-- Cow`
Asserts: `count('△') + count('▽') == 1` — the merged fan-out keeps exactly one from-end
triangle glyph on the parent border (either orientation counts; `▽` is the flipped
variant).

### `class_empty_class_is_plain_titled_box` (mermaid.rs:4499) — PORTABLE
Input: `classDiagram\n class Loner\n A --> Loner` — contains `Loner`.

### `class_unknown_statement_falls_back` (mermaid.rs:4505) — PORTABLE
Input: `classDiagram\n A --> B\n total garbage here` — fallback box containing
`mermaid: classDiagram`.

### `class_member_cap_ellipsis` (mermaid.rs:4511) — PORTABLE
Input: `class Big { +field0 .. +field11 }` (12 members) plus `A --> Big`.
Asserts: contains `+field7`; does **not** contain `+field9`; contains `…`. (So at least
8 members render, member index 9+ is cut, and an ellipsis line marks the cut. `+field8`
presence is unspecified by the test.)

### `class_direction_lr` (mermaid.rs:4524) — PORTABLE
Input: `classDiagram\n direction LR\n A --> B`
Asserts: the first line containing the character `A` also contains `B` (nodes share a
row under `direction LR`).

---

## Group 10: ER diagrams

### `er_renders_entities_and_relationship_labels` (mermaid.rs:4531) — PORTABLE
Input:
```
erDiagram
 CUSTOMER ||--o{ ORDER : places
 CUSTOMER {
 string name PK "full name"
 int custNumber
 }
```
Asserts: contains `CUSTOMER`, `ORDER`, `string name PK`; does **not** contain `full name`
(quoted attribute comments are dropped); contains `1 places 0..*` (cardinality folding:
`<left-card> <label> <right-card>`); contains `├` (attribute compartment rule).

### `er_cardinality_map` (mermaid.rs:4547) — PORTABLE
Unit test of `parse_er_op` (mermaid.rs:1310) returning `(left, right, LineKind)`:
- `||--||` → `("1", "1")`; `|o--o|` → `("0..1", "0..1")`; `}o--o{` → `("0..*", "0..*")`;
  `}|--|{` → `("1..*", "1..*")`; `||--o{` → `("1", "0..*")` — all `LineKind::Solid`.
- `||..o{` → `LineKind::Dotted`.
- `||==o{` → `None`; `garbage` → `None`.

### `er_non_identifying_renders_dotted` (mermaid.rs:4566) — PORTABLE
Input: `erDiagram\n A ||..o{ B : uses` — contains `╎` or `╌`.

### `er_relationships_have_no_arrowheads` (mermaid.rs:4572) — PORTABLE
Input: `erDiagram\n A ||--o{ B : has`
Asserts: none of `▼ ▲ ◄ ▶ △ ◆ ◇` appear (note `▽` is not in the checked set).

### `er_entity_alias_label` (mermaid.rs:4580) — PORTABLE
Input: `erDiagram\n p[Person] ||--o{ a["Bank Account"] : owns`
Asserts: contains `Person` and `Bank Account` (bracket alias labels, quoted and unquoted).

### `er_unquoted_label_and_bare_entity_decl` (mermaid.rs:4587) — PORTABLE
Input: `erDiagram\n LONER\n A ||--|| B : linked`
Parse asserts: 3 nodes (bare entity declaration counts). Render asserts: contains `LONER`
and `1 linked 1`.

### `er_attribute_cap_ellipsis` (mermaid.rs:4598) — PORTABLE
Input: `BIG { int f0 .. int f11 }` (12 attrs) plus `BIG ||--|| OTHER : x`.
Asserts: contains `int f7`; not `int f9`; contains `…` (same cap behavior as class
members).

### `er_unknown_statement_falls_back` (mermaid.rs:4611) — PORTABLE
Input: `erDiagram\n A ||--|| B : ok\n utter nonsense statement` — fallback
`mermaid: erDiagram`.

---

## Group 11: State diagrams

### `state_diagram_renders_states_and_transitions` (mermaid.rs:4841) — PORTABLE
Input: `stateDiagram-v2\n [*] --> Idle\n Idle --> Running: start\n Running --> [*]`
Asserts: contains `Idle`, `Running`, `start`, `▼`; exactly **2** `●` (start marker and
end marker are distinct nodes); first `●` row < `Idle` row < last `●` row.

### `state_v1_header_renders` (mermaid.rs:4861) — PORTABLE
Input: `stateDiagram\n A --> B` (v1 header) — contains `▼`.

### `state_boxes_are_rounded` (mermaid.rs:4867) — PORTABLE
Input: `stateDiagram-v2\n A --> B` — contains `╭`; contains **no** `┌` (state nodes are
rounded rects).

### `state_alias_label_renders` (mermaid.rs:4874) — PORTABLE
Input: `stateDiagram-v2\n state "Waiting for input" as W\n W --> Done` — contains
`Waiting for input`.

### `state_choice_parses_as_diamond` (mermaid.rs:4880) — PORTABLE
Input: `stateDiagram-v2\n state c <<choice>>\n A --> c\n c --> B: yes\n c --> D: no`
Asserts: node `c` has `Shape::Diamond`; 3 edges.

### `state_description_sets_label` (mermaid.rs:4890) — PORTABLE
Input: `stateDiagram-v2\n s2 : waits patiently\n A --> s2` — contains `waits patiently`.

### `state_direction_lr` (mermaid.rs:4896) — PORTABLE
Input: `stateDiagram-v2\n direction LR\n A --> B --> C` vs `stateDiagram-v2\n A --> B`.
Asserts: LR line count ≤ TD line count + 2 (stays flat); first line containing `A` also
contains `B`.

### `state_composite_contents_render_flat` (mermaid.rs:4908) — PORTABLE
Input: `stateDiagram-v2\n state Active {\n A --> B\n }\n Active --> Done`
Asserts: contains `Active`, `A`, `B`, `Done` — composite blocks are flattened (contents
render as ordinary states, no frame required).

### `state_notes_are_skipped` (mermaid.rs:4916) — PORTABLE
Input: `stateDiagram-v2\n A --> B\n note right of A: inline note\n note left of B\n block text\n end note`
Asserts: contains `▼`; does **not** contain `note` (case-sensitive) nor `block text` —
both inline and block notes are dropped without triggering fallback.

### `state_back_transition_uses_lane` (mermaid.rs:4926) — PORTABLE
Input: `stateDiagram-v2\n A --> B\n B --> C\n C --> B: retry` — contains `◄` and `retry`.

### `state_unknown_statement_falls_back` (mermaid.rs:4933) — PORTABLE
Input: `stateDiagram-v2\n A --> B\n some garbage line` — fallback
`mermaid: stateDiagram-v2`.

### `state_over_cap_falls_back` (mermaid.rs:4939) — PORTABLE
Input: 600 transitions ` S{i} --> S{i+1}` (601 nodes, 600 edges) — fallback
`mermaid: stateDiagram-v2` (exceeds MAX_NODES=128 / MAX_EDGES=512).

### `state_extra_dash_arrow_tolerated` (mermaid.rs:4949) — PORTABLE
Input: `stateDiagram-v2\n A ---> B` — 1 edge, 2 nodes (`--->` accepted).

### `state_description_preserves_choice_shape` (mermaid.rs:4956) — PORTABLE
Two parses:
- `state c <<choice>>` then `c : pick a path` → node `c` keeps `Shape::Diamond` and gets
  label `"pick a path"`.
- `state c <<choice>>` then `state "pick" as c` → keeps `Shape::Diamond`, label `"pick"`.

### `state_chained_transitions_parse_as_separate_edges` (mermaid.rs:4971) — PORTABLE
Input: `stateDiagram-v2\n A --> B --> C`
Asserts: 3 nodes, 2 edges (A→B, B→C, verified via index); keys `B`, `C` exist; no node
label contains `-->`.

### `state_chain_with_markers_and_label` (mermaid.rs:4995) — PORTABLE
Input: `stateDiagram-v2\n [*] --> A --> B: done`
Asserts: 2 edges; some edge has label `done` (the test does not pin which chain link gets
it); render contains `●` and `done`.

### `state_dangling_chain_falls_back` (mermaid.rs:5005) — PORTABLE
Input: `stateDiagram-v2\n A --> B -->` (trailing arrow, no target) — fallback
`mermaid: stateDiagram-v2`.

---

## Group 12: Sequence diagrams

### `sequence_renders_actors_and_messages` (mermaid.rs:5011) — PORTABLE
Input: `sequenceDiagram\n Alice->>Bob: Hello Bob\n Bob-->>Alice: Hi Alice`
Asserts: contains `Alice`, `Bob`, `Hello Bob`; `▶` (solid rightward call); `◄` (reply);
`╌` (reply line dashed); `│ Alice │` appears exactly **2** times (actor boxes repeated at
top and bottom).

### `sequence_participant_as_label` (mermaid.rs:5027) — PORTABLE
Input: `sequenceDiagram\n participant C as Client\n participant S as Server\n C->>S: GET /`
Asserts: contains `Client` and `Server` (alias display names).

### `sequence_declared_order_wins` (mermaid.rs:5036) — PORTABLE, Option-cmp
Input: `sequenceDiagram\n participant B\n participant A\n A->>B: hi`
Asserts: on `out.lines().nth(1)` (the **second** line — an actor-box row), `find('B') <
find('A')`: declaration order, not message order, sets left-to-right actor order.

### `sequence_self_message_loops` (mermaid.rs:5046) — PORTABLE
Input: `sequenceDiagram\n A->>A: think` — contains `╮`, `╯`, `think` (self-message loop
drawn with rounded corners).

### `sequence_cross_head` (mermaid.rs:5054) — PORTABLE
Input: `sequenceDiagram\n A-x B: lost` — contains `×` (U+00D7 multiplication sign).

### `sequence_note_over_renders_box` (mermaid.rs:5060) — PORTABLE
Input: `sequenceDiagram\n A->>B: hi\n Note over A,B: happy path` — contains `happy path`.

### `sequence_autonumber_prefixes_messages` (mermaid.rs:5066) — PORTABLE
Input: `sequenceDiagram\n autonumber\n A->>B: one\n B->>A: two`
Asserts: contains `1. one` and `2. two` — prefix format is `N. ` (number, period, space),
numbering starts at 1.

### `sequence_loop_renders_divider_and_end` (mermaid.rs:5073) — PORTABLE
Input: `sequenceDiagram\n A->>B: hi\n loop retry x3\n A->>B: again\n end`
Asserts: contains `loop retry x3` and ` end ` (note single-space padding on both sides —
the divider text is embedded in a rule row).

### `sequence_rect_block_is_invisible` (mermaid.rs:5080) — PORTABLE
Input: `sequenceDiagram\n rect rgb(0,0,0)\n A->>B: hi\n end`
Asserts: no `rect` substring; no ` end ` substring — `rect`/its `end` are silently
swallowed.

### `sequence_box_end_does_not_close_enclosing_block` (mermaid.rs:5087) — PORTABLE
Input:
```
sequenceDiagram
 loop l1
 box g
 participant A
 end
 A->>B: hi
 A->>B: bye
 end
```
Asserts: ` end ` appears exactly **once** (the `box`'s `end` is silent; the `loop`'s
`end` renders); row order `loop l1` < `hi` and `bye` < ` end ` (messages stay inside the
loop block); no `box` substring.

### `sequence_critical_option_renders_dividers` (mermaid.rs:5106) — PORTABLE
Input: `sequenceDiagram\n critical connect\n A->>B: try\n option timeout\n A->>A: log\n end`
Asserts: contains `critical connect`, `option timeout`, ` end `.

### `sequence_long_label_widens_gap` (mermaid.rs:5119) — PORTABLE
Input: `sequenceDiagram\n A->>B: a very long message label that needs room\n B-->>A: ok`
Asserts: the full label `a very long message label that needs room` appears untruncated.

### `sequence_unparseable_arrow_falls_back` (mermaid.rs:5188) — PORTABLE
Input: `sequenceDiagram\n ->>B: orphan` (missing source actor) — fallback
`mermaid: sequenceDiagram`.

### `sequence_unknown_statement_falls_back` (mermaid.rs:5194) — PORTABLE
Input: `sequenceDiagram\n A->>B: hi\n garbage statement here` — fallback
`mermaid: sequenceDiagram`.

### `sequence_over_wide_falls_back` (mermaid.rs:5200) — PORTABLE
Input: `sequenceDiagram\n A->>B: this label is far wider than the available pane width`
rendered at **width 30** — fallback `mermaid: sequenceDiagram`.

### `sequence_over_cap_falls_back` (mermaid.rs:5213) — PORTABLE
Input: 600 messages ` A->>B: msg {i}` — fallback `mermaid: sequenceDiagram`.

### `sequence_activation_markers_are_stripped` (mermaid.rs:5223) — PORTABLE
Input: `sequenceDiagram\n A->>+B: call\n B-->>-A: return`
Asserts: contains `call` and `return`; art contains **no** `+` character anywhere
(activation `+`/`-` markers stripped from both actor names and rendering).

### `sequence_rows_are_rectangular_and_sentinel_free` (mermaid.rs:5231) — PORTABLE
Input: `sequenceDiagram\n Alice->>Bob: hi\n Note over Alice: solo note`
Asserts: no `CONT` (`'\u{0}'`) character leaks into plain output; contains `solo note`.

---

## Group 13: Fallback box & width/oversize limits

### `unsupported_diagram_uses_fallback_box` (mermaid.rs:3905) — PORTABLE
Input: `gantt\n title Plan\n section A\n task :a1, 2024-01-01, 30d`
Asserts: contains `mermaid: gantt` (fallback header format is `mermaid: <first-token>`)
and `Plan` (raw source is shown inside the box).

### `blank_source_returns_none` (mermaid.rs:3912) — PORTABLE
`render("   \n  ", &styles(), Some(80))` returns `None` (Go: nil) — whitespace-only
input produces nothing, not a fallback box.

### `adversarial_chain_falls_back` (mermaid.rs:4078) — PORTABLE
Input: 10,000 statements ` N{i} --> N{i+1}` under `graph TD` — fallback `mermaid: graph`
(node/edge caps exceeded).

### `single_statement_chain_over_cap_falls_back` (mermaid.rs:4088) — PORTABLE
Input: one single statement `N0-->N1-->...-->N10000` under `graph LR` — fallback
`mermaid: graph` (caps enforced even within one chained statement).

### `fallback_styled_and_plain_widths_match` (mermaid.rs:4112) — **ADAPT**
Input: `gantt\n title Plan\n a\n` at width 120.
Asserts: `styled_lines.len() == plain_lines.len()`; for every row, the sum of the
display widths of the styled line's span contents equals the plain line's display width;
and every plain line's width equals `plain_lines[0]`'s width (the fallback box is a
perfect rectangle). **Adapt:** replace Ratatui `Line.spans` with the Go port's Role-span
representation; the invariant (per-row styled/plain width equality + rectangularity)
ports directly.

### `over_wide_diagram_falls_back` (mermaid.rs:4128) — PORTABLE
Input: `flowchart LR\n A[aaaaaaaaaaaaaaaaaaaa] --> B[bbbbbbbbbbbbbbbbbbbb] --> C[cccccccccccccccccccc]`
At width 40: fallback containing `mermaid: flowchart`; max fallback line width ≤
`src.len()` (byte length of the source, a loose bound). At width 120 the **same** source
renders as art (some line contains `▶`).

### `too_wide_fallback_appends_hint_below_box` (mermaid.rs:4146) — PORTABLE
Same over-wide source at width 40. Asserts:
- header contains `mermaid: flowchart` but **not** `(too wide)` (header stays plain);
- raw source retained (`flowchart LR` present);
- the fallback box bottom row contains `╰` (rounded bottom-left corner);
- a row containing `too wide` exists **below** the box-bottom row;
- the note contains `open the image`;
- every line width ≤ 40.

### `unsupported_diagram_fallback_not_flagged_too_wide` (mermaid.rs:4185) — PORTABLE
Input: same gantt source as 3905 — contains `mermaid: gantt`; does **not** contain
`too wide` (only `Oversize::Width` failures get the hint; unsupported types and cell-cap
failures do not).

### `fitting_diagram_has_no_width_warning` (mermaid.rs:4195) — PORTABLE
Input: `flowchart LR\n A[Start] --> B[End]` — no `too wide`; no `mermaid: flowchart`
(draws art, not the box); contains `▶`.

### `fallback_wraps_long_lines_to_max_width` (mermaid.rs:4382) — PORTABLE
Input: `gantt\n title a very long line that should wrap inside the fallback box nicely`
at width 40.
Asserts: all lines width ≤ 40; every row except the first and last starts with `│` **and**
ends with `│` (source lines wrap inside the box, borders intact); contains `nicely`
(no truncation).

---

## Group 14: Unicode width / sentinel invariants

### `wide_glyph_box_stays_aligned` (mermaid.rs:3925) — PORTABLE
Input: `graph TD\n A[日本語ab]` at width 120.
Asserts: all non-blank lines have identical display width (`unicode-width` semantics —
each CJK glyph counts 2); no line contains `CONT` (`'\u{0}'`). This is the key
double-width correctness test.

---

## Porting checklist for the Go test harness

1. Mirror `plain()` exactly: render at max width **120**, join `plain_lines` with `\n`.
2. Mirror `ordered_ranks()` for the layout unit tests (needs package-internal access to
   `parse_graph`, `compute_ranks`, `order_ranks`, `count_crossings`, and the
   node-index-ascending initial bucketing).
3. Expose (package-internal) equivalents of: `wrap_label`, `decode_html_entities`,
   `parse_state`, `parse_class`, `parse_er`, `parse_er_op`, `parse_sequence`,
   `push_member`, `push_er_attribute`, plus the enums/fields listed in "General facts".
4. Use a display-width function equivalent to Rust `unicode-width` for all `.width()`
   assertions.
5. Exact-glyph vocabulary the tests pin (the port must emit precisely these characters):
   `┌ └ ┐ ├ ┤ │ ─ ┬ ┼` (light box/lines), `╭ ╮ ╯ ╰` (rounded), `╎ ╌` (dotted),
   `┃ ┏ ┓ ┳` (thick), heads `▼ ▲ ◄ ▶`, class/ER heads `△ ▽ ◆ ◇`, ASCII `o` (circle
   head) and `×` (sequence cross), state markers `●`, ellipsis `…`, guillemets `« »`.
6. Exact strings pinned: fallback header `mermaid: <type>`; width note contains
   `too wide` and `open the image` and sits below the box; sequence dividers render the
   keyword + text with single-space padding (` end `, `loop retry x3`,
   `critical connect`, `option timeout`); autonumber prefix `N. `; cardinality foldings
   `1 places 0..*`, `1 linked 1`, `many attends 1`; subgraph titles space-padded
   (` Group One `).
7. Exact counts pinned: arrowhead counts (merge=1 `▼`, fan-out=2 `▼`, crossing=2 `▼`,
   back-edge lanes 1 vs 2 `◄`, subgraph tests 3 `▼`/3 `▶`), actor box repetition
   (2× `│ Alice │`), `△+▽ == 1`, `●` count 2, ` end ` count 1, and the
   line-count equalities (crossing = parallel + 1; fan-out = baseline; LR < TD).
