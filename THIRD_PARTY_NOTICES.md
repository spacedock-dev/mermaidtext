# Third-Party Notices

## xAI Grok Build — terminal Mermaid renderer

This module is a Go port of the terminal Mermaid renderer from xAI's
`grok-build` repository. The port is derived from this exact revision:

- **Copyright notice (as in the upstream LICENSE):** Copyright 2023-2026 SpaceXAI
- **Repository:** https://github.com/xai-org/grok-build
- **Commit:** `b189869b7755d2b482969acf6c92da3ecfeffd36`
- **Source file:** `crates/codegen/xai-grok-markdown/src/mermaid.rs`
- **License:** Apache License 2.0
  (https://github.com/xai-org/grok-build/blob/b189869b7755d2b482969acf6c92da3ecfeffd36/LICENSE)

A verbatim copy of the pinned source file is vendored at
`upstream/mermaid.rs` for provenance and parity comparison. The Apache-2.0
license text is included in this repository as `LICENSE`.

Files in this module substantially derived from the Rust source carry an
attribution header naming the upstream file and commit. Intentional
behavioral differences between the port and the upstream implementation are
documented in `PORTING.md`.
