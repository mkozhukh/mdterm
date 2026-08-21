package mdterm

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Display-width measurement and line breaking (spec §14.2, §14.4).
//
// Table geometry is counted in terminal columns, so this file walks a rendered
// string as a sequence of units: escape sequences, which occupy no columns and
// must never be split; forced newlines; and display clusters, which are the
// smallest thing a wrap may separate.
//
// Malformed UTF-8 is treated as a one-column unit and passed through unchanged,
// so invalid input can neither stall the walk nor read out of bounds (spec §18.3).

// Unit kinds returned by nextUnit.
const (
	unitCluster = iota
	unitEscape
	unitNewline
)

// nextUnit classifies the next unit of s and reports its byte length and width.
// It always makes progress on a nonempty string.
func nextUnit(s string) (n, w, kind int) {
	switch {
	case s[0] == 0x1b:
		if n := escapeLen(s); n > 0 {
			return n, 0, unitEscape
		}
		return 1, 0, unitEscape
	case s[0] == '\n':
		return 1, 0, unitNewline
	}
	n, w = clusterLen(s)
	return n, w, unitCluster
}

// escapeLen measures a terminal escape sequence: a CSI sequence ends at its
// final byte, an OSC string at BEL or ST. An unterminated sequence claims the
// rest of the string rather than being mistaken for text.
func escapeLen(s string) int {
	if len(s) < 2 || s[0] != 0x1b {
		return 0
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= '@' && s[i] <= '~' {
				return i + 1
			}
		}
		return len(s)
	case ']':
		for i := 2; i < len(s); i++ {
			if s[i] == 0x07 {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}
		return len(s)
	}
	return 2
}

// Cluster continuation characters that carry emoji presentation.
const (
	runeVS15    = 0xFE0E // text presentation selector
	runeVS16    = 0xFE0F // emoji presentation selector
	runeKeycap  = 0x20E3
	runeZWJ     = 0x200D
	skinFirst   = 0x1F3FB
	skinLast    = 0x1F3FF
	tagFirst    = 0xE0020
	tagLast     = 0xE007F
	regionFirst = 0x1F1E6
	regionLast  = 0x1F1FF
)

// clusterLen measures one display cluster: a base character plus the combining
// marks, variation selectors, modifiers, tag characters, and zero-width-joined
// members that present as a single cell (spec §14.2).
func clusterLen(s string) (n, w int) {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size <= 1 {
		return 1, 1
	}
	n, w = size, runeWidth(r)

	// A flag is exactly two regional indicators and occupies two columns.
	if r >= regionFirst && r <= regionLast {
		if r2, s2 := utf8.DecodeRuneInString(s[n:]); r2 >= regionFirst && r2 <= regionLast {
			return n + s2, 2
		}
	}

	for n < len(s) {
		r2, s2 := utf8.DecodeRuneInString(s[n:])
		if r2 == utf8.RuneError && s2 <= 1 {
			return n, w
		}
		switch {
		case r2 == runeVS16, r2 == runeKeycap, r2 >= skinFirst && r2 <= skinLast:
			n, w = n+s2, 2
		case r2 == runeVS15:
			n, w = n+s2, 1
		case r2 >= tagFirst && r2 <= tagLast:
			n += s2
		case r2 == runeZWJ:
			// The joined member belongs to this cluster, which stays one cell.
			n += s2
			if n < len(s) {
				r3, s3 := utf8.DecodeRuneInString(s[n:])
				if r3 == utf8.RuneError && s3 <= 1 {
					return n, w
				}
				n, w = n+s3, 2
			}
		case isZeroWidthRune(r2):
			n += s2
		default:
			return n, w
		}
	}
	return n, w
}

// isZeroWidthRune reports whether a rune adds no columns of its own: combining
// marks and format controls.
func isZeroWidthRune(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r)
}

// runeWidth reports the columns a single base character occupies.
func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x20 || r == 0x7f:
		return 0
	case r < 0xa0:
		return 1
	case isZeroWidthRune(r):
		return 0
	case isWideRune(r):
		return 2
	}
	return 1
}

// wideRanges lists the code points that terminals draw two columns wide: East
// Asian Wide and Fullwidth characters plus the emoji that default to emoji
// presentation.
var wideRanges = [...][2]rune{
	{0x1100, 0x115F}, {0x231A, 0x231B}, {0x2329, 0x232A}, {0x23E9, 0x23EC},
	{0x23F0, 0x23F0}, {0x23F3, 0x23F3}, {0x25FD, 0x25FE}, {0x2614, 0x2615},
	{0x2648, 0x2653}, {0x267F, 0x267F}, {0x2693, 0x2693}, {0x26A1, 0x26A1},
	{0x26AA, 0x26AB}, {0x26BD, 0x26BE}, {0x26C4, 0x26C5}, {0x26CE, 0x26CE},
	{0x26D4, 0x26D4}, {0x26EA, 0x26EA}, {0x26F2, 0x26F3}, {0x26F5, 0x26F5},
	{0x26FA, 0x26FA}, {0x26FD, 0x26FD}, {0x2705, 0x2705}, {0x270A, 0x270B},
	{0x2728, 0x2728}, {0x274C, 0x274C}, {0x274E, 0x274E}, {0x2753, 0x2755},
	{0x2757, 0x2757}, {0x2795, 0x2797}, {0x27B0, 0x27B0}, {0x27BF, 0x27BF},
	{0x2B1B, 0x2B1C}, {0x2B50, 0x2B50}, {0x2B55, 0x2B55},
	{0x2E80, 0x303E}, {0x3041, 0x33FF}, {0x3400, 0x4DBF}, {0x4E00, 0x9FFF},
	{0xA000, 0xA4CF}, {0xA960, 0xA97F}, {0xAC00, 0xD7A3}, {0xF900, 0xFAFF},
	{0xFE10, 0xFE19}, {0xFE30, 0xFE6F}, {0xFF00, 0xFF60}, {0xFFE0, 0xFFE6},
	{0x16FE0, 0x16FE4}, {0x17000, 0x18AFF}, {0x1B000, 0x1B2FF},
	{0x1F004, 0x1F004}, {0x1F0CF, 0x1F0CF}, {0x1F18E, 0x1F18E},
	{0x1F191, 0x1F19A}, {0x1F1E6, 0x1F1FF}, {0x1F200, 0x1F320},
	{0x1F32D, 0x1F335}, {0x1F337, 0x1F37C}, {0x1F37E, 0x1F393},
	{0x1F3A0, 0x1F3CA}, {0x1F3CF, 0x1F3D3}, {0x1F3E0, 0x1F3F0},
	{0x1F3F4, 0x1F3F4}, {0x1F3F8, 0x1F43E}, {0x1F440, 0x1F440},
	{0x1F442, 0x1F4FC}, {0x1F4FF, 0x1F53D}, {0x1F54B, 0x1F54E},
	{0x1F550, 0x1F567}, {0x1F57A, 0x1F57A}, {0x1F595, 0x1F596},
	{0x1F5A4, 0x1F5A4}, {0x1F5FB, 0x1F64F}, {0x1F680, 0x1F6C5},
	{0x1F6CC, 0x1F6CC}, {0x1F6D0, 0x1F6D2}, {0x1F6D5, 0x1F6D7},
	{0x1F6EB, 0x1F6EC}, {0x1F6F4, 0x1F6FC}, {0x1F7E0, 0x1F7EB},
	{0x1F90C, 0x1F93A}, {0x1F93C, 0x1F945}, {0x1F947, 0x1F9FF},
	{0x1FA70, 0x1FAFF}, {0x20000, 0x2FFFD}, {0x30000, 0x3FFFD},
}

func isWideRune(r rune) bool {
	lo, hi := 0, len(wideRanges)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		switch {
		case r < wideRanges[mid][0]:
			hi = mid - 1
		case r > wideRanges[mid][1]:
			lo = mid + 1
		default:
			return true
		}
	}
	return false
}

// displayWidth reports the columns s occupies, ignoring escape sequences. A
// forced newline starts a new line, so the result is the widest line.
func displayWidth(s string) int {
	best, col := 0, 0
	for i := 0; i < len(s); {
		n, w, kind := nextUnit(s[i:])
		if kind == unitNewline {
			if col > best {
				best = col
			}
			col = 0
		} else {
			col += w
		}
		i += n
	}
	if col > best {
		best = col
	}
	return best
}

// --- break opportunities ---------------------------------------------------

// breakPunct lists the punctuation after which a wrap reads naturally, which is
// mostly what holds paths and URLs together (spec §14.4).
const breakPunct = "/-_.?&=,;:"

// breakState tracks what preceded the current position so that break
// opportunities can be recognised while walking a string once.
type breakState struct {
	prevSpace bool
	prevPunct bool
	prevWide  bool
	started   bool
}

// allows reports whether a wrap may occur immediately before a cluster of the
// given width, whose first byte is c.
func (b *breakState) allows(w int, space bool) bool {
	if !b.started || space {
		return false
	}
	return b.prevSpace || b.prevPunct || (b.prevWide && w == 2)
}

func (b *breakState) advance(s string, w int) {
	space := isBreakSpace(s)
	b.prevSpace = space
	b.prevPunct = !space && len(s) == 1 && strings.IndexByte(breakPunct, s[0]) >= 0
	b.prevWide = w == 2
	b.started = true
}

func isBreakSpace(s string) bool { return s == " " || s == "\t" }

// minRunWidth reports the longest stretch of s that has no break opportunity
// inside it, which is the narrowest column that can hold s without splitting a
// word (spec §14.2).
func minRunWidth(s string) int {
	best, run := 0, 0
	var st breakState
	for i := 0; i < len(s); {
		n, w, kind := nextUnit(s[i:])
		unit := s[i : i+n]
		i += n
		if kind == unitEscape {
			continue
		}
		if kind == unitNewline {
			if run > best {
				best = run
			}
			run, st = 0, breakState{}
			continue
		}
		if st.allows(w, isBreakSpace(unit)) {
			if run > best {
				best = run
			}
			run = 0
		}
		// Whitespace is dropped at a wrap boundary, so it never widens a run.
		if !isBreakSpace(unit) {
			run += w
		}
		st.advance(unit, w)
	}
	if run > best {
		best = run
	}
	return best
}
