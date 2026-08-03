# Proposal: interactive subgraph collapse for TUI consumers

Written 2026-08-03 from a read-only feasibility scout. Status: proposed, not
scheduled. The verdict is feasible-cheap, with one measurement gating the work.

## The problem

Clustered flowcharts outgrow terminal rendering fast. The motivating case is a
~40-node lineage graph (subgraph clusters by directory) that subspace-tui
cannot present: native diagrams are hard-capped at 88 columns
(`subspace-tui/native_mermaid.go`, `nativeMermaidMaxWidth`), and the cap is
all-or-nothing. A too-wide diagram falls back to raw source; there is no
panning, scrolling, or clipping inside a diagram block. Interactive collapse
(fold a subgraph to one node, expand on demand) would let large clustered
graphs present within the cap.

## Mechanism: collapse lives in the caller, not this library

The renderer is a pure function: source and width in, art out, no state, no
event loop. That stays true. Collapse is a source rewrite the consumer applies
before calling `Render`:

1. The consumer keeps a set of collapsed subgraph ids per diagram block.
2. For each collapsed id, rewrite the Mermaid source: replace the whole
   `subgraph X ... end` block with a single node `X[label (+N)]`, and re-anchor
   every edge that crosses the subgraph boundary to `X`.
3. Re-render. The grouped layout already supports the collapse primitive: a
   node whose id matches a subgraph id acts as a proxy for the group
   (`grouped.go:28-33`), and empty groups are dropped.

On the subspace-tui side the machinery exists too: per-block render cache keyed
on width (`native_mermaid.go:230`), and a presentation revision counter that
invalidates document layout on block toggles (`model.go:730`). The changes are
a collapsed-ids set in block state, the cache key extended from width to width
plus collapse state, and a keybinding to toggle the selected cluster.

No changes to this library. Doing collapse inside the library instead would
mean exporting the parse model and owning a divergence from the pinned
upstream's byte-for-byte parity contract (38 golden outputs, `PORTING.md`).
Not worth it while the source rewrite works.

## Gate first: the 88-column measurement

The riskiest assumption is that collapsed states actually fit. Before any
interaction design, measure the real target graph at several collapse levels:

```
go run ./cmd/mermaidtext -width 88 < collapsed-variant.mmd
```

If no useful collapsed state lands under 88 columns, stop here: the browser
viewer (the graph's `--json` data contract consumed by a react-flow surface)
is the right home for that graph, and this proposal is not needed for it.

## Scope and limits

- Flowcharts with subgraphs only; other diagram types are out of scope.
- Library caps apply: 24 subgraphs, 6 nesting levels, 128 nodes, 512 edges.
- This is the excerpt-scale answer (a neighborhood, a cluster). The full-estate
  interactive viewer is a different surface and a different project.

## Effort

Caller-side only, small: the source rewrite, the cache-key extension, one
keybinding. Library-side: none.
