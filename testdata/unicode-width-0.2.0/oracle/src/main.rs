// ABOUTME: Dumps unicode-width 0.2.0 width facts (char widths, str-width corpus,
// ABOUTME: internal lookup ranges and predicate sets) that pin the Go port's parity.
//
// Run via gen.sh, which vendors the crate's tables.rs as src/uw_tables.rs
// (checksum-verified) so this binary can also dump the crate's internal
// (width, WidthInfo) channel and ligature predicates used by the Go
// table generator. The public-API dumps (char_width.txt, str_corpus.txt)
// are the parity contract; the rest are generator inputs.

use std::env;
use std::fmt::Write as _;
use std::fs;
use std::path::Path;

use unicode_width::{UnicodeWidthChar, UnicodeWidthStr};

#[allow(dead_code)]
mod uw_tables;

/// All Unicode scalar values, in order.
fn scalars() -> impl Iterator<Item = char> {
    (0u32..=0x10FFFF).filter_map(char::from_u32)
}

/// Writes `lo hi value...` lines (hex bounds) merging equal-value runs.
/// The surrogate gap is bridged: a run continues across it when the value
/// matches on both sides.
fn dump_ranges<V: PartialEq + Clone>(
    path: &Path,
    value_of: impl Fn(char) -> V,
    format_value: impl Fn(&V) -> String,
) {
    let mut out = String::new();
    let mut run: Option<(u32, u32, V)> = None;
    for c in scalars() {
        let v = value_of(c);
        match &mut run {
            Some((_, hi, rv)) if *rv == v => *hi = c as u32,
            _ => {
                if let Some((lo, hi, rv)) = run.take() {
                    writeln!(out, "{:04X} {:04X} {}", lo, hi, format_value(&rv)).unwrap();
                }
                run = Some((c as u32, c as u32, v));
            }
        }
    }
    if let Some((lo, hi, rv)) = run {
        writeln!(out, "{:04X} {:04X} {}", lo, hi, format_value(&rv)).unwrap();
    }
    fs::write(path, out).unwrap();
}

/// Writes `lo hi` lines for the runs where the predicate holds.
fn dump_set(path: &Path, pred: impl Fn(char) -> bool) {
    let mut out = String::new();
    let mut run: Option<(u32, u32)> = None;
    for c in scalars() {
        if pred(c) {
            match &mut run {
                // Bridge the surrogate gap like dump_ranges does.
                Some((_, hi)) if *hi + 1 == c as u32 || (*hi == 0xD7FF && c as u32 == 0xE000) => {
                    *hi = c as u32
                }
                _ => {
                    if let Some((lo, hi)) = run.take() {
                        writeln!(out, "{:04X} {:04X}", lo, hi).unwrap();
                    }
                    run = Some((c as u32, c as u32));
                }
            }
        }
    }
    if let Some((lo, hi)) = run {
        writeln!(out, "{:04X} {:04X}", lo, hi).unwrap();
    }
    fs::write(path, out).unwrap();
}

/// Quotes a string as a Go double-quoted literal (strconv.Unquote-compatible).
fn go_quote(s: &str) -> String {
    let mut out = String::from("\"");
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            c if (' '..='~').contains(&c) => out.push(c),
            c if (c as u32) <= 0xFFFF => write!(out, "\\u{:04X}", c as u32).unwrap(),
            c => write!(out, "\\U{:08X}", c as u32).unwrap(),
        }
    }
    out.push('"');
    out
}

struct SplitMix64(u64);

impl SplitMix64 {
    fn next(&mut self) -> u64 {
        self.0 = self.0.wrapping_add(0x9E3779B97F4A7C15);
        let mut z = self.0;
        z = (z ^ (z >> 30)).wrapping_mul(0xBF58476D1CE4E5B9);
        z = (z ^ (z >> 27)).wrapping_mul(0x94D049BB133111EB);
        z ^ (z >> 31)
    }

    fn below(&mut self, n: u64) -> u64 {
        self.next() % n
    }
}

/// Codepoint pools that exercise every branch of the str-width state machine.
const POOLS: &[(u32, u32)] = &[
    (0x0020, 0x007E), // ASCII printable
    (0x0000, 0x001F), // C0 controls
    (0x007F, 0x00A0), // DEL, C1 controls, NBSP
    (0x0300, 0x036F), // combining diacritics (incl. U+0338)
    (0x0591, 0x05C7), // Hebrew niqqud/cantillation
    (0x05D0, 0x05EA), // Hebrew letters (incl. lamed U+05DC)
    (0x0620, 0x064A), // Arabic letters (incl. lam U+0644, alef forms)
    (0x064B, 0x065F), // Arabic harakat
    (0x0900, 0x097F), // Devanagari (matras, virama)
    (0x1160, 0x11FF), // Hangul jamo V/T
    (0x1780, 0x17DD), // Khmer (coeng-eligible letters, sign coeng, beyyal)
    (0x1A10, 0x1A17), // Buginese ya / vowel signs
    (0x200C, 0x200D), // ZWNJ, ZWJ
    (0x2D30, 0x2D7F), // Tifinagh (consonants, joiner)
    (0x2600, 0x27BF), // misc symbols and dingbats (text/emoji presentation)
    (0x4E00, 0x4E80), // CJK ideographs
    (0xA4F8, 0xA4FD), // Lisu tone letters
    (0xFE00, 0xFE0F), // variation selectors (VS15/VS16)
    (0xFF01, 0xFF60), // fullwidth forms
    (0x20E3, 0x20E3), // combining enclosing keycap
    (0x1F1E6, 0x1F1FF), // regional indicators
    (0x1F300, 0x1F6FF), // emoji
    (0x1F3FB, 0x1F3FF), // skin-tone modifiers
    (0x1F900, 0x1F9FF), // supplemental emoji (modifier bases)
    (0x10C00, 0x10C48), // Old Turkic
    (0xE0020, 0xE007F), // tag characters
];

fn random_corpus(rng: &mut SplitMix64, n: usize) -> Vec<String> {
    let mut out = Vec::with_capacity(n);
    for _ in 0..n {
        let len = rng.below(13);
        let mut s = String::new();
        for _ in 0..len {
            let (lo, hi) = POOLS[rng.below(POOLS.len() as u64) as usize];
            let cp = lo + (rng.below((hi - lo + 1) as u64) as u32);
            if let Some(c) = char::from_u32(cp) {
                s.push(c);
            }
        }
        out.push(s);
    }
    out
}

fn crafted_corpus() -> Vec<String> {
    let mut c: Vec<String> = Vec::new();

    // Every control char: alone, embedded, doubled.
    for cp in (0u32..0x20).chain(0x7F..0xA0) {
        let ch = char::from_u32(cp).unwrap();
        c.push(ch.to_string());
        c.push(format!("a{ch}b"));
        c.push(format!("{ch}{ch}"));
    }
    // CR/LF clustering.
    for s in ["\r\n", "\n\r", "\r\r\n\n", "a\r\nb", "\r\n\r\n", "\u{85}\r\n"] {
        c.push(s.to_string());
    }

    // ZWJ emoji sequences: 2/3/4-person families, interleaved VS16, partials.
    for s in [
        "\u{1F468}\u{200D}\u{1F469}",
        "\u{1F468}\u{200D}\u{1F469}\u{200D}\u{1F467}",
        "\u{1F468}\u{200D}\u{1F469}\u{200D}\u{1F467}\u{200D}\u{1F466}",
        "\u{1F468}\u{FE0F}\u{200D}\u{1F469}",
        "\u{1F468}\u{200D}\u{FE0F}\u{1F469}",
        "\u{2764}\u{FE0F}\u{200D}\u{1F525}",
        "\u{2764}\u{200D}\u{1F525}",
        "\u{1F469}\u{200D}\u{2764}\u{FE0F}\u{200D}\u{1F48B}\u{200D}\u{1F468}",
        "\u{1F3F3}\u{FE0F}\u{200D}\u{1F308}",
        "\u{1F3F3}\u{200D}\u{1F308}",
        "\u{1F468}\u{200D}",
        "\u{200D}\u{1F469}",
        "\u{200D}",
        "a\u{200D}b",
        "\u{1F468}\u{200D}\u{1F469}x\u{1F467}",
    ] {
        c.push(s.to_string());
    }

    // Emoji modifier (skin tone) sequences.
    for s in [
        "\u{1F44D}\u{1F3FD}",
        "\u{1F3FD}",
        "a\u{1F3FD}",
        "\u{1F468}\u{1F3FF}\u{200D}\u{1F9B1}",
        "\u{261D}\u{1F3FB}",
    ] {
        c.push(s.to_string());
    }

    // VS16/VS15 presentation sequences on emoji, text, and ideographic bases.
    for s in [
        "\u{2764}\u{FE0F}", "\u{2764}\u{FE0E}", "\u{2764}",
        "\u{26A0}\u{FE0F}", "\u{26A0}\u{FE0E}", "\u{26A0}",
        "\u{2702}\u{FE0F}", "\u{2702}",
        "\u{1F600}\u{FE0E}", "\u{1F600}\u{FE0F}",
        "a\u{FE0F}", "a\u{FE0E}",
        "\u{4E00}\u{FE0E}", "\u{4E00}\u{FE0F}",
        "\u{1F237}\u{FE0E}", // Enclosed Ideographic Supplement: excluded from text seqs
        "\u{FE0F}", "\u{FE0E}", "\u{FE0F}\u{FE0F}", "\u{FE0E}\u{FE0F}",
        "\u{2764}\u{FE0F}\u{FE0E}", "\u{2764}\u{FE0E}\u{FE0F}",
    ] {
        c.push(s.to_string());
    }

    // Keycap sequences 0-9 # * with and without VS16.
    for base in "0123456789#*".chars() {
        c.push(format!("{base}\u{FE0F}\u{20E3}"));
        c.push(format!("{base}\u{20E3}"));
    }
    c.push("\u{20E3}".to_string());

    // Arabic lam-alef ligatures: every lam-joining char before several alef
    // forms, alone, with harakat between, with ZWJ between, and inside words.
    let lams = ['\u{644}', '\u{6B5}', '\u{6B6}', '\u{6B7}', '\u{6B8}', '\u{76A}', '\u{8A6}', '\u{8C7}'];
    let alefs = ['\u{622}', '\u{623}', '\u{625}', '\u{627}', '\u{671}', '\u{675}', '\u{774}', '\u{872}'];
    for &l in &lams {
        for &a in &alefs {
            c.push(format!("{l}{a}"));
        }
    }
    for s in [
        "\u{644}\u{64E}\u{627}",
        "\u{644}\u{651}\u{64E}\u{627}",
        "\u{644}\u{200D}\u{627}",
        "\u{644}\u{64B}\u{64C}\u{623}",
        "\u{633}\u{644}\u{627}\u{645}",
        "\u{627}\u{644}\u{644}\u{647}",
        "\u{644}\u{627}\u{644}\u{627}",
        "\u{627}\u{644}",
        "\u{644}",
        "\u{627}",
    ] {
        c.push(s.to_string());
    }

    // Hebrew: niqqud after letters, alef-ZWJ-lamed ligature.
    for s in [
        "\u{5D1}\u{5B0}\u{5E8}\u{5B5}\u{5D0}",
        "\u{5D1}\u{5BC}\u{5B0}\u{5E8}\u{5B5}\u{5D0}\u{5E9}\u{5B4}\u{5C1}\u{5D9}\u{5EA}",
        "\u{5B0}", "\u{591}", "a\u{5B0}",
        "\u{5D0}\u{200D}\u{5DC}",
        "\u{5D0}\u{5DC}",
        "\u{5DC}\u{200D}\u{5D0}",
        "\u{5DC}",
    ] {
        c.push(s.to_string());
    }

    // Indic: matras, virama clusters.
    for s in [
        "\u{915}\u{94D}\u{937}\u{93F}",
        "\u{939}\u{93F}\u{928}\u{94D}\u{926}\u{940}",
        "\u{94D}", "\u{93F}", "क",
    ] {
        c.push(s.to_string());
    }

    // Khmer: coeng signs, beyyal, independent vowel qaa.
    for s in [
        "\u{1780}\u{17D2}\u{1780}",
        "\u{17D2}\u{1780}",
        "\u{1780}\u{17D2}",
        "\u{1798}\u{17D2}\u{1798}",
        "\u{17D8}", "\u{17A4}", "\u{1794}\u{17D8}",
    ] {
        c.push(s.to_string());
    }

    // Tifinagh bi-consonants via joiner and ZWJ.
    for s in [
        "\u{2D31}\u{2D7F}\u{2D31}",
        "\u{2D31}\u{200D}\u{2D31}",
        "\u{2D31}\u{2D7F}",
        "\u{2D7F}\u{2D31}",
        "\u{2D7F}",
        "\u{2D6F}\u{200D}\u{2D65}",
    ] {
        c.push(s.to_string());
    }

    // Lisu tone letters.
    for s in ["\u{A4F8}\u{A4FC}", "\u{A4FB}\u{A4FD}", "\u{A4FC}", "\u{A4F8}", "\u{A4FC}\u{A4F8}"] {
        c.push(s.to_string());
    }

    // Buginese <a, -i> ZWJ ya.
    for s in [
        "\u{1A15}\u{1A17}\u{200D}\u{1A10}",
        "\u{1A15}\u{1A17}\u{1A10}",
        "\u{1A17}\u{200D}\u{1A10}",
        "\u{1A15}\u{1A17}",
    ] {
        c.push(s.to_string());
    }

    // Old Turkic orkhon ligature.
    for s in ["\u{10C32}\u{200D}\u{10C03}", "\u{10C32}\u{10C03}", "\u{200D}\u{10C03}"] {
        c.push(s.to_string());
    }

    // Regional indicators and tag sequences.
    for s in [
        "\u{1F1FA}\u{1F1F8}",
        "\u{1F1FA}\u{1F1F8}\u{1F1EB}\u{1F1F7}",
        "\u{1F1FA}",
        "\u{1F1FA}\u{1F1F8}\u{1F1EB}",
        "\u{1F1FA}\u{200D}\u{1F1F8}",
        "\u{1F3F4}\u{E0067}\u{E0062}\u{E0065}\u{E006E}\u{E0067}\u{E007F}",
        "\u{1F3F4}\u{E0067}\u{E0062}",
        "\u{E007F}",
    ] {
        c.push(s.to_string());
    }

    // Hangul jamo and syllables.
    for s in ["\u{115F}", "\u{1160}", "\u{11A8}", "\u{D55C}\u{AE00}", "\u{1100}\u{1161}\u{11A8}"] {
        c.push(s.to_string());
    }

    // `<`, `=`, `>` with U+0338 (CJK-only ligature; pins the non-CJK result).
    for s in ["<\u{338}", "=\u{338}", ">\u{338}", "=\u{338}=", "a\u{338}"] {
        c.push(s.to_string());
    }

    // Renderer-adjacent plain text.
    for s in [
        "", " ", "abc", "日本語ab", "cafe\u{301}", "╭─╮", " mermaid: gantt ",
        "\u{5D1}\u{5B0}\u{5E8}\u{5B5}\u{5D0} hebrew", "\u{26A0}\u{FE0F} warn",
    ] {
        c.push(s.to_string());
    }

    c
}

fn main() {
    let out_dir = env::args().nth(1).expect("usage: width-oracle <out-dir>");
    let out = Path::new(&out_dir);
    fs::create_dir_all(out).unwrap();

    // Self-check: the vendored tables copy must agree with the crate.
    for c in scalars() {
        assert_eq!(
            uw_tables::single_char_width(c),
            UnicodeWidthChar::width(c),
            "vendored tables.rs disagrees with unicode-width 0.2.0 at U+{:04X}",
            c as u32
        );
    }

    // Contract: public char widths (None -> 0) over all scalar values.
    dump_ranges(
        &out.join("char_width.txt"),
        |c| UnicodeWidthChar::width(c).unwrap_or(0),
        |w| w.to_string(),
    );

    // Contract: public str widths over the crafted + random corpus.
    let mut corpus = crafted_corpus();
    corpus.extend(random_corpus(&mut SplitMix64(0x5EED_CAFE_D00D_F00D), 2000));
    let mut body = String::new();
    for s in &corpus {
        writeln!(body, "{}\t{}", UnicodeWidthStr::width(s.as_str()), go_quote(s)).unwrap();
    }
    fs::write(out.join("str_corpus.txt"), body).unwrap();

    // Generator inputs: internal lookup_width (width, WidthInfo) pairs.
    dump_ranges(
        &out.join("lookup_width.txt"),
        uw_tables::oracle_lookup_width,
        |(w, info)| format!("{} {:04X}", w, info),
    );

    // Generator inputs: predicate sets used by the str-width state machine.
    dump_set(&out.join("ligature_transparent.txt"), uw_tables::oracle_is_ligature_transparent);
    dump_set(&out.join("transparent_zero_width.txt"), uw_tables::oracle_is_transparent_zero_width);
    dump_set(&out.join("emoji_presentation.txt"), uw_tables::starts_emoji_presentation_seq);
    dump_set(
        &out.join("text_presentation.txt"),
        uw_tables::starts_non_ideographic_text_presentation_seq,
    );
    dump_set(&out.join("emoji_modifier_base.txt"), uw_tables::is_emoji_modifier_base);

    println!("dumped {} corpus strings to {}", corpus.len(), out.display());
}
