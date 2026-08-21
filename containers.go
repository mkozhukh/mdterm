package mdterm

import (
	"bytes"
	"strings"
)

// Container blocks (spec §8.1): block quotes, admonitions, lists, list items,
// and the admonition tag that retypes a quote.
//
// Every container measures indentation relative to its parent's content column,
// so each level strips only its own prefix and hands the remainder on.

// maxContainerDepth bounds the open-container stack defensively (spec §18.2).
// Past the cap no further container opens and the line stays leaf content, so
// enter and leave events remain balanced.
const maxContainerDepth = 64

type containerKind uint8

const (
	ctQuote containerKind = iota
	ctAdmonition
	ctList
	ctItem
)

// container is one open block container.
type container struct {
	kind    containerKind
	ordered bool   // list: ordered rather than bulleted
	delim   byte   // list: bullet character, or the delimiter after the number
	indent  int    // item: columns of continuation indentation
	admon   string // admonition: normalized type
	blank   bool   // list: a blank line has been seen since the last item opened
}

// blockOf maps a container to the block kind it reports.
func blockOf(c container) blockKind {
	switch c.kind {
	case ctQuote:
		return blockQuote
	case ctAdmonition:
		return blockAdmonition
	case ctItem:
		return blockItem
	}
	if c.ordered {
		return blockOrderedList
	}
	return blockUnorderedList
}

// listMarker describes a recognised bullet or ordered-list marker.
type listMarker struct {
	ordered bool
	start   int  // ordered list start number
	delim   byte // '-', '+', '*', or '.' / ')' for an ordered list
	width   int  // bytes of the marker itself
	pad     int  // columns of whitespace between the marker and the content
	empty   bool // the marker is followed by nothing but whitespace
}

// scanListMarker recognises a list marker at the start of a line's content.
// A thematic break outranks a bullet, so callers must test that first.
func scanListMarker(li lineInfo) (listMarker, bool) {
	if li.blank || li.indent >= 4 {
		return listMarker{}, false
	}
	b := li.rest()
	var m listMarker
	switch c := b[0]; c {
	case '-', '+', '*':
		m.delim, m.width = c, 1
	default:
		i := 0
		for i < len(b) && i < 9 && isASCIIDigit(b[i]) {
			i++
		}
		if i == 0 || i >= len(b) || (b[i] != '.' && b[i] != ')') {
			return listMarker{}, false
		}
		for _, c := range b[:i] {
			m.start = m.start*10 + int(c-'0')
		}
		m.ordered, m.delim, m.width = true, b[i], i+1
	}

	rest := b[m.width:]
	if len(rest) == 0 {
		m.empty, m.pad = true, 1
		return m, true
	}
	if rest[0] != ' ' && rest[0] != '\t' {
		return listMarker{}, false
	}
	col, n := li.indent+m.width, 0
	j := 0
	for j < len(rest) {
		switch rest[j] {
		case ' ':
			n++
		case '\t':
			n += tabStop - (col+n)%tabStop
		default:
			goto done
		}
		j++
	}
done:
	switch {
	case j == len(rest):
		// Nothing but whitespace: the item is empty and owns one column.
		m.empty, m.pad = true, 1
	case n > 4:
		// Five or more columns start indented code inside the item, so the
		// item itself owns only one of them (CommonMark).
		m.pad = 1
	default:
		m.pad = n
	}
	return m, true
}

// admonitionTag recognises the bracketed type that turns a block quote into an
// admonition (spec §12.5). Unknown types are accepted and fall back to the
// default admonition style.
func admonitionTag(b []byte) (string, bool) {
	b = bytes.TrimRight(b, " \t")
	if len(b) < 4 || b[0] != '[' || b[1] != '!' || b[len(b)-1] != ']' {
		return "", false
	}
	name := b[2 : len(b)-1]
	for _, c := range name {
		if !isASCIILetter(c) {
			return "", false
		}
	}
	return strings.ToLower(string(name)), true
}

// taskMarker recognises a task-list checkbox at the start of item content and
// returns the content after it (spec §8.1).
func taskMarker(b []byte) (checked bool, rest []byte, ok bool) {
	if len(b) < 3 || b[0] != '[' || b[2] != ']' {
		return false, nil, false
	}
	switch b[1] {
	case ' ', 'x', 'X':
	default:
		return false, nil, false
	}
	rest = b[3:]
	if len(rest) > 0 {
		if rest[0] != ' ' && rest[0] != '\t' {
			return false, nil, false
		}
		rest = rest[1:]
	}
	return b[1] != ' ', rest, true
}

// dropCols removes n columns of leading whitespace. A tab straddling the
// boundary is replaced by the columns it still owes, which needs a fresh slice.
func dropCols(raw []byte, n int) []byte {
	col, i := 0, 0
	for i < len(raw) && col < n {
		switch raw[i] {
		case ' ':
			col++
		case '\t':
			col += tabStop - col%tabStop
		default:
			return raw[i:]
		}
		i++
	}
	if col > n {
		out := make([]byte, 0, col-n+len(raw)-i)
		for k := col - n; k > 0; k-- {
			out = append(out, ' ')
		}
		return append(out, raw[i:]...)
	}
	return raw[i:]
}

// stripQuoteMarker removes a '>' and the one optional space that may follow it.
func stripQuoteMarker(b []byte) []byte {
	b = b[1:]
	if len(b) == 0 {
		return b
	}
	switch b[0] {
	case ' ':
		return b[1:]
	case '\t':
		return dropCols(b, 1)
	}
	return b
}

// startsBlock reports whether a line would begin a new block, which is what
// disqualifies it from lazily continuing a paragraph in an unmatched container
// (spec §8.1). interrupts says whether an open paragraph is in the way, which
// restricts which list items may start one.
func startsBlock(li lineInfo, interrupts bool) bool {
	if li.blank || li.indent >= 4 {
		return false
	}
	if li.rest()[0] == '>' {
		return true
	}
	if isThematicBreak(li) {
		return true
	}
	if _, _, ok := scanATX(li); ok {
		return true
	}
	if _, _, ok := scanFenceOpen(li); ok {
		return true
	}
	if _, ok := scanHTMLBlockStart(li, true); ok {
		return true
	}
	if m, ok := scanListMarker(li); ok {
		if !interrupts {
			return true
		}
		return !m.empty && (!m.ordered || m.start == 1)
	}
	return false
}
