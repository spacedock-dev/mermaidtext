#!/bin/sh
# ABOUTME: Regenerates the unicode-width 0.2.0 parity dumps in the parent
# ABOUTME: directory by vendoring the crate's tables.rs and running the oracle.
set -eu

cd "$(dirname "$0")"

TABLES_SHA256=54753db78d67856fd202b4b072772c8c8a3f3297332a4f7bd77c84966946ea79

cargo fetch >/dev/null
CRATE_DIR=$(ls -d "${CARGO_HOME:-$HOME/.cargo}"/registry/src/*/unicode-width-0.2.0 | head -1)
GOT=$(shasum -a 256 "$CRATE_DIR/src/tables.rs" | cut -d' ' -f1)
if [ "$GOT" != "$TABLES_SHA256" ]; then
    echo "tables.rs checksum mismatch: got $GOT want $TABLES_SHA256" >&2
    exit 1
fi

# Vendor the generated tables and expose the private items the oracle dumps.
# Compiled without the "cjk" feature, the copy is exactly the non-CJK config.
cp "$CRATE_DIR/src/tables.rs" src/uw_tables.rs
cat >>src/uw_tables.rs <<'EOF'

// Oracle accessors appended by gen.sh; not part of upstream tables.rs.
pub fn oracle_lookup_width(c: char) -> (u8, u16) {
    let (w, info) = lookup_width(c);
    (w, info.0)
}

pub fn oracle_is_transparent_zero_width(c: char) -> bool {
    is_transparent_zero_width(c)
}

pub fn oracle_is_ligature_transparent(c: char) -> bool {
    is_ligature_transparent(c)
}
EOF

cargo run --release --quiet -- ..
