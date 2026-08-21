package mdterm

import "strings"

// Cell wrapping (spec §14.4).
//
// A table cell holds rendered bytes, styles included, so a wrap may not simply
// cut the string: every slice must carry the styles that were in effect where it
// begins and must leave the terminal clean where it ends. ansiState is that
// carried-over context.

// maxAnsiState bounds the accumulated style prefix defensively (spec §18.2).
const maxAnsiState = 1024

type ansiState struct {
	sgr  string // SGR sequences in effect since the last reset
	link string // the OSC 8 opener currently in effect
}

// apply folds one escape sequence into the state.
func (a *ansiState) apply(seq string) {
	if strings.HasPrefix(seq, osc8Prefix) {
		if seq == osc8Close {
			a.link = ""
		} else {
			a.link = seq
		}
		return
	}
	if len(seq) < 3 || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return // not a style sequence
	}
	if isSGRReset(seq) {
		a.sgr = ""
		return
	}
	if len(a.sgr)+len(seq) <= maxAnsiState {
		a.sgr += seq
	}
}

// isSGRReset reports whether an SGR sequence clears every attribute, which is
// what lets the accumulated prefix be discarded rather than grown.
func isSGRReset(seq string) bool {
	for i := 2; i < len(seq)-1; i++ {
		if seq[i] != '0' && seq[i] != ';' {
			return false
		}
	}
	return true
}

// prefix reinstates the state at the start of a slice; suffix leaves the
// terminal clean at its end.
func (a ansiState) prefix() string { return a.link + a.sgr }

func (a ansiState) suffix() string {
	var s string
	if a.sgr != "" {
		s += ColorReset
	}
	if a.link != "" {
		s += osc8Close
	}
	return s
}

// stateAfter replays the escape sequences in s[from:to] onto st.
func stateAfter(s string, from, to int, st ansiState) ansiState {
	for i := from; i < to; {
		n, _, kind := nextUnit(s[i:])
		if kind == unitEscape {
			st.apply(s[i : i+n])
		}
		i += n
	}
	return st
}

// wrapCell splits rendered cell content into slices of at most w display
// columns. Every slice is self-contained: it opens with the styles active where
// it starts and closes whatever it leaves open. There is always at least one
// slice, so an empty cell still contributes a line.
func wrapCell(s string, w int) []string {
	if w < 1 {
		w = 1
	}
	var out []string
	start, st := 0, ansiState{}
	for {
		end, resume, done := sliceEnd(s, start, w)
		// The state is carried over the whole consumed range, not just the
		// visible part, so a sequence inside dropped whitespace is not lost.
		next := stateAfter(s, start, resume, st)
		out = append(out, st.prefix()+s[start:end]+next.suffix())
		if done {
			return out
		}
		st, start = next, resume
	}
}

// sliceEnd finds where the slice beginning at start ends, where the next one
// resumes, and whether it is the last. A preferred break is used when one fits;
// otherwise the slice ends at a cluster boundary so that progress is guaranteed
// and no cluster is ever split.
func sliceEnd(s string, start, w int) (end, resume int, done bool) {
	col := 0
	var bs breakState
	brkEnd, brkResume := -1, -1
	for i := start; i < len(s); {
		n, cw, kind := nextUnit(s[i:])
		if kind == unitEscape {
			i += n
			continue
		}
		if kind == unitNewline {
			return trimBreakSpace(s, start, i), i + n, false
		}
		unit := s[i : i+n]
		space := isBreakSpace(unit)
		if bs.allows(cw, space) {
			if e := trimBreakSpace(s, start, i); e > start {
				brkEnd, brkResume = e, i
			}
		}
		// Whitespace is dropped at a wrap boundary, so it never overflows.
		if col+cw > w && col > 0 && !space {
			if brkEnd > start {
				return brkEnd, brkResume, false
			}
			return i, i, false
		}
		col += cw
		bs.advance(unit, cw)
		i += n
	}
	return trimBreakSpace(s, start, len(s)), len(s), true
}

// trimBreakSpace moves an end offset back over the breakable whitespace that a
// wrap omits (spec §14.4).
func trimBreakSpace(s string, start, end int) int {
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return end
}

// padSlice lays one wrapped slice out in a column of w display columns
// according to its alignment (spec §14.4).
func padSlice(slice string, w int, a tableAlign) string {
	pad := w - displayWidth(slice)
	if pad <= 0 {
		return slice
	}
	switch a {
	case alignRight:
		return strings.Repeat(" ", pad) + slice
	case alignCenter:
		// An odd remainder goes to the right.
		left := pad / 2
		return strings.Repeat(" ", left) + slice + strings.Repeat(" ", pad-left)
	default:
		return slice + strings.Repeat(" ", pad)
	}
}
