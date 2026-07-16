// ABOUTME: Terminal display-width and identifier-character helpers used by all phases.
// ABOUTME: charWidth/stringWidth port unicode-width 0.2.0 (non-CJK) exactly.
// Ports the width semantics of crates/codegen/xai-grok-markdown/src/mermaid.rs in
// https://github.com/xai-org/grok-build at commit
// b189869b7755d2b482969acf6c92da3ecfeffd36 (Apache-2.0), whose Cargo.lock pins
// unicode-width 0.2.0. charWidth mirrors UnicodeWidthChar::width (None -> 0)
// and stringWidth mirrors UnicodeWidthStr::width, including its reverse-scan
// state machine for CRLF, emoji ZWJ/VS16/keycap sequences, and script
// ligatures. The lookup tables and state machine derive from unicode-width
// 0.2.0 (Apache-2.0 OR MIT); see THIRD_PARTY_NOTICES.md. Parity is pinned by
// the dumps in testdata/unicode-width-0.2.0/ (width_parity_test.go).

package mermaidtext

import (
	"sort"
	"unicode"
	"unicode/utf8"
)

// widthLookupRange assigns every codepoint in lo..hi a display width and the
// widthInfo consumed by stringWidth's state machine.
type widthLookupRange struct {
	lo, hi rune
	width  uint8
	info   widthInfo
}

// runeRange is an inclusive codepoint interval.
type runeRange struct{ lo, hi rune }

// widthInfo is the state carried right-to-left through a string by
// stringWidth, mirroring unicode-width 0.2.0's WidthInfo bit layout.
type widthInfo uint16

const (
	infoDefault                              widthInfo = 0
	infoLineFeed                             widthInfo = 0b0000000000000001
	infoEmojiModifier                        widthInfo = 0b0000000000000010
	infoRegionalIndicator                    widthInfo = 0b0000000000000011
	infoSeveralRegionalIndicator             widthInfo = 0b0000000000000100
	infoEmojiPresentation                    widthInfo = 0b0000000000000101
	infoZWJEmojiPresentation                 widthInfo = 0b0001000000000110
	infoVS16ZWJEmojiPresentation             widthInfo = 0b1001000000000110
	infoKeycapZWJEmojiPresentation           widthInfo = 0b0001000000000111
	infoVS16KeycapZWJEmojiPresentation       widthInfo = 0b1001000000000111
	infoRegionalIndicatorZWJPresentation     widthInfo = 0b0000000000001001
	infoEvenRegionalIndicatorZWJPresentation widthInfo = 0b0000000000001010
	infoOddRegionalIndicatorZWJPresentation  widthInfo = 0b0000000000001011
	infoTagEndZWJEmojiPresentation           widthInfo = 0b0000000000010000
	infoTagD1EndZWJEmojiPresentation         widthInfo = 0b0000000000010001
	infoTagD2EndZWJEmojiPresentation         widthInfo = 0b0000000000010010
	infoTagD3EndZWJEmojiPresentation         widthInfo = 0b0000000000010011
	infoTagA1EndZWJEmojiPresentation         widthInfo = 0b0000000000011001
	infoTagA2EndZWJEmojiPresentation         widthInfo = 0b0000000000011010
	infoTagA3EndZWJEmojiPresentation         widthInfo = 0b0000000000011011
	infoTagA4EndZWJEmojiPresentation         widthInfo = 0b0000000000011100
	infoTagA5EndZWJEmojiPresentation         widthInfo = 0b0000000000011101
	infoTagA6EndZWJEmojiPresentation         widthInfo = 0b0000000000011110
	infoVariationSelector15                  widthInfo = 0b0100000000000000
	infoVariationSelector16                  widthInfo = 0b1000000000000000
	infoJoiningGroupAlef                     widthInfo = 0b0011000011111111
	infoHebrewLetterLamed                    widthInfo = 0b0011100000000000
	infoZWJHebrewLetterLamed                 widthInfo = 0b0011110000000000
	infoBugineseLetterYa                     widthInfo = 0b0011100000000001
	infoZWJBugineseLetterYa                  widthInfo = 0b0011110000000001
	infoBugineseVowelSignIZWJLetterYa        widthInfo = 0b0011110000000010
	infoTifinaghConsonant                    widthInfo = 0b0011100000000011
	infoZWJTifinaghConsonant                 widthInfo = 0b0011110000000011
	infoTifinaghJoinerConsonant              widthInfo = 0b0011110000000100
	infoLisuToneLetterMyaNaJeu               widthInfo = 0b0011110000000101
	infoOldTurkicLetterOrkhonI               widthInfo = 0b0011100000000110
	infoZWJOldTurkicLetterOrkhonI            widthInfo = 0b0011110000000110
	infoKhmerCoengEligibleLetter             widthInfo = 0b0011110000000111
)

// isLigatureTransparent reports whether ligature-transparent characters and
// ZWJ pass through this state (5th MSB).
func (w widthInfo) isLigatureTransparent() bool {
	return w&0b0000_1000_0000_0000 == 0b0000_1000_0000_0000
}

// setZWJBit records a ZWJ seen inside a ligature-transparent state (6th MSB).
func (w widthInfo) setZWJBit() widthInfo {
	return w | 0b0000_0100_0000_0000
}

// isEmojiPresentation reports a pending VS16 (top bit).
func (w widthInfo) isEmojiPresentation() bool {
	return w&0b1000_0000_0000_0000 == 0b1000_0000_0000_0000
}

// isZWJEmojiPresentation reports a pending VS16 inside a ZWJ emoji sequence.
func (w widthInfo) isZWJEmojiPresentation() bool {
	return w&0b1011_0000_0000_0000 == 0b1001_0000_0000_0000
}

// setEmojiPresentation records a VS16 against this state.
func (w widthInfo) setEmojiPresentation() widthInfo {
	if w&0b0010_0000_0000_0000 == 0b0010_0000_0000_0000 ||
		w&0b1001_0000_0000_0000 == 0b0001_0000_0000_0000 {
		return w | 0b1000_0000_0000_0000
	}
	return infoVariationSelector16
}

// unsetEmojiPresentation drops a pending VS16 that formed no sequence.
func (w widthInfo) unsetEmojiPresentation() widthInfo {
	if w&0b0010_0000_0000_0000 == 0b0010_0000_0000_0000 {
		return w & 0b0111_1111_1111_1111
	}
	return infoDefault
}

// isTextPresentation reports a pending VS15 (2nd MSB).
func (w widthInfo) isTextPresentation() bool {
	return w&0b0100_0000_0000_0000 == 0b0100_0000_0000_0000
}

// setTextPresentation records a VS15 against this state.
func (w widthInfo) setTextPresentation() widthInfo {
	if w&0b0010_0000_0000_0000 == 0b0010_0000_0000_0000 {
		return w | 0b0100_0000_0000_0000
	}
	return 0b0100_0000_0000_0000
}

// unsetTextPresentation drops a pending VS15 that formed no sequence.
func (w widthInfo) unsetTextPresentation() widthInfo {
	return w & 0b1011_1111_1111_1111
}

// lookupWidth returns the display width and state-machine info of r, the
// non-CJK lookup_width of unicode-width 0.2.0.
func lookupWidth(r rune) (int, widthInfo) {
	n := sort.Search(len(widthLookupRanges), func(i int) bool {
		return widthLookupRanges[i].lo > r
	})
	if n == 0 || r > widthLookupRanges[n-1].hi {
		// Unassigned by the dump (surrogates, out-of-range values): the
		// upstream tables map such gaps to width 1 with no special info.
		return 1, infoDefault
	}
	e := widthLookupRanges[n-1]
	return int(e.width), e.info
}

// inRuneRanges reports whether r falls in one of the sorted ranges.
func inRuneRanges(r rune, ranges []runeRange) bool {
	n := sort.Search(len(ranges), func(i int) bool { return ranges[i].lo > r })
	return n > 0 && r <= ranges[n-1].hi
}

// charWidth returns the terminal display columns of r (mermaid.rs:50):
// UnicodeWidthChar::width with control and unmeasurable characters as 0.
func charWidth(r rune) int {
	if r < 0x7F {
		if r >= 0x20 {
			return 1
		}
		return 0
	}
	if r >= 0xA0 {
		w, _ := lookupWidth(r)
		return w
	}
	return 0
}

// widthInStr returns r's width contribution before state info (to its right
// in the string) and the state for the character preceding r, porting
// unicode-width 0.2.0's width_in_str.
func widthInStr(r rune, info widthInfo) (int, widthInfo) {
	if info.isEmojiPresentation() {
		if inRuneRanges(r, emojiPresentationRanges) {
			if info.isZWJEmojiPresentation() {
				return 0, infoEmojiPresentation
			}
			return 2, infoEmojiPresentation
		}
		info = info.unsetEmojiPresentation()
	}
	if r <= 0xA0 {
		switch {
		case r == '\n':
			return 1, infoLineFeed
		case r == '\r' && info == infoLineFeed:
			return 0, infoDefault
		default:
			return 1, infoDefault
		}
	}
	if info != infoDefault {
		if r == 0xFE0F {
			return 0, info.setEmojiPresentation()
		}
		if r == 0xFE0E {
			return 0, info.setTextPresentation()
		}
		if info.isTextPresentation() {
			if inRuneRanges(r, textPresentationRanges) {
				return 1, infoDefault
			}
			info = info.unsetTextPresentation()
		}
		if info.isLigatureTransparent() {
			if r == 0x200D {
				return 0, info.setZWJBit()
			}
			if inRuneRanges(r, ligatureTransparentRanges) {
				return 0, info
			}
		}

		switch {
		// Arabic lam-alef ligature.
		case info == infoJoiningGroupAlef &&
			(r == 0x0644 || (0x06B5 <= r && r <= 0x06B8) || r == 0x076A || r == 0x08A6 || r == 0x08C7):
			return 0, infoDefault
		case info == infoJoiningGroupAlef && inRuneRanges(r, transparentZeroWidthRanges):
			return 0, infoJoiningGroupAlef

		// Hebrew alef-ZWJ-lamed ligature.
		case info == infoZWJHebrewLetterLamed && r == 0x05D0:
			return 0, infoDefault

		// Khmer coeng signs.
		case info == infoKhmerCoengEligibleLetter && r == 0x17D2:
			return -1, infoDefault

		// Buginese <a, -i> ZWJ ya ligature.
		case info == infoZWJBugineseLetterYa && r == 0x1A17:
			return 0, infoBugineseVowelSignIZWJLetterYa
		case info == infoBugineseVowelSignIZWJLetterYa && r == 0x1A15:
			return 0, infoDefault

		// Tifinagh bi-consonants.
		case (info == infoTifinaghConsonant || info == infoZWJTifinaghConsonant) && r == 0x2D7F:
			return 1, infoTifinaghJoinerConsonant
		case info == infoZWJTifinaghConsonant && ((0x2D31 <= r && r <= 0x2D65) || r == 0x2D6F):
			return 0, infoDefault
		case info == infoTifinaghJoinerConsonant && ((0x2D31 <= r && r <= 0x2D65) || r == 0x2D6F):
			return -1, infoDefault

		// Lisu tone letter combinations.
		case info == infoLisuToneLetterMyaNaJeu && 0xA4F8 <= r && r <= 0xA4FB:
			return 0, infoDefault

		// Old Turkic ligature.
		case info == infoZWJOldTurkicLetterOrkhonI && r == 0x10C32:
			return 0, infoDefault

		// Emoji modifier.
		case info == infoEmojiModifier && inRuneRanges(r, emojiModifierBaseRanges):
			return 0, infoEmojiPresentation

		// Regional indicator pairs.
		case (info == infoRegionalIndicator || info == infoSeveralRegionalIndicator) &&
			0x1F1E6 <= r && r <= 0x1F1FF:
			return 1, infoSeveralRegionalIndicator

		// ZWJ emoji sequences.
		case (info == infoEmojiPresentation || info == infoSeveralRegionalIndicator ||
			info == infoEvenRegionalIndicatorZWJPresentation ||
			info == infoOddRegionalIndicatorZWJPresentation ||
			info == infoEmojiModifier) && r == 0x200D:
			return 0, infoZWJEmojiPresentation
		case info == infoZWJEmojiPresentation && r == 0x20E3:
			return 0, infoKeycapZWJEmojiPresentation
		case info == infoVS16ZWJEmojiPresentation && inRuneRanges(r, emojiPresentationRanges):
			return 0, infoEmojiPresentation
		case info == infoVS16KeycapZWJEmojiPresentation &&
			(('0' <= r && r <= '9') || r == '#' || r == '*'):
			return 0, infoEmojiPresentation
		case info == infoZWJEmojiPresentation && 0x1F1E6 <= r && r <= 0x1F1FF:
			return 1, infoRegionalIndicatorZWJPresentation
		case (info == infoRegionalIndicatorZWJPresentation ||
			info == infoOddRegionalIndicatorZWJPresentation) && 0x1F1E6 <= r && r <= 0x1F1FF:
			return -1, infoEvenRegionalIndicatorZWJPresentation
		case info == infoEvenRegionalIndicatorZWJPresentation && 0x1F1E6 <= r && r <= 0x1F1FF:
			return 3, infoOddRegionalIndicatorZWJPresentation
		case info == infoZWJEmojiPresentation && 0x1F3FB <= r && r <= 0x1F3FF:
			return 0, infoEmojiModifier
		case info == infoZWJEmojiPresentation && r == 0xE007F:
			return 0, infoTagEndZWJEmojiPresentation
		case info == infoTagEndZWJEmojiPresentation && 0xE0061 <= r && r <= 0xE007A:
			return 0, infoTagA1EndZWJEmojiPresentation
		case info == infoTagA1EndZWJEmojiPresentation && 0xE0061 <= r && r <= 0xE007A:
			return 0, infoTagA2EndZWJEmojiPresentation
		case info == infoTagA2EndZWJEmojiPresentation && 0xE0061 <= r && r <= 0xE007A:
			return 0, infoTagA3EndZWJEmojiPresentation
		case info == infoTagA3EndZWJEmojiPresentation && 0xE0061 <= r && r <= 0xE007A:
			return 0, infoTagA4EndZWJEmojiPresentation
		case info == infoTagA4EndZWJEmojiPresentation && 0xE0061 <= r && r <= 0xE007A:
			return 0, infoTagA5EndZWJEmojiPresentation
		case info == infoTagA5EndZWJEmojiPresentation && 0xE0061 <= r && r <= 0xE007A:
			return 0, infoTagA6EndZWJEmojiPresentation
		case (info == infoTagEndZWJEmojiPresentation ||
			info == infoTagA1EndZWJEmojiPresentation ||
			info == infoTagA2EndZWJEmojiPresentation ||
			info == infoTagA3EndZWJEmojiPresentation ||
			info == infoTagA4EndZWJEmojiPresentation) && 0xE0030 <= r && r <= 0xE0039:
			return 0, infoTagD1EndZWJEmojiPresentation
		case info == infoTagD1EndZWJEmojiPresentation && 0xE0030 <= r && r <= 0xE0039:
			return 0, infoTagD2EndZWJEmojiPresentation
		case info == infoTagD2EndZWJEmojiPresentation && 0xE0030 <= r && r <= 0xE0039:
			return 0, infoTagD3EndZWJEmojiPresentation
		case (info == infoTagA3EndZWJEmojiPresentation ||
			info == infoTagA4EndZWJEmojiPresentation ||
			info == infoTagA5EndZWJEmojiPresentation ||
			info == infoTagA6EndZWJEmojiPresentation ||
			info == infoTagD3EndZWJEmojiPresentation) && r == 0x1F3F4:
			return 0, infoEmojiPresentation
		case info == infoZWJEmojiPresentation:
			if _, ri := lookupWidth(r); ri == infoEmojiPresentation {
				return 0, infoEmojiPresentation
			}
		}
	}

	w, ri := lookupWidth(r)
	return w, ri
}

// stringWidth returns the display columns of s, matching the unicode-width
// crate's UnicodeWidthStr::width used upstream: characters are scanned
// right-to-left so ligatures and emoji sequences cluster; unlike a plain sum
// of charWidth, control characters count 1.
func stringWidth(s string) int {
	sum := 0
	info := infoDefault
	for i := len(s); i > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
		d, next := widthInStr(r, info)
		sum += d
		info = next
	}
	return sum
}

// isAlphanumeric matches Rust char::is_alphanumeric: the Alphabetic property
// (letters plus Other_Alphabetic) or any Unicode number category.
func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Other_Alphabetic, r) || unicode.IsNumber(r)
}

// isIDChar reports whether r may appear in a node identifier (mermaid.rs:385).
func isIDChar(r rune) bool {
	return isAlphanumeric(r) || r == '_'
}
