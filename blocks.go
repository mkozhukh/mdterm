package mdterm

import "bytes"

// Line scanning helpers for leaf classification (spec §8.2).
//
// Indentation is measured in columns with tab stops of four, as CommonMark
// requires, so a tab can be partially consumed by a container or code prefix.

const tabStop = 4

// lineInfo describes one logical line's leading whitespace.
type lineInfo struct {
	raw    []byte
	offset int  // byte offset of the first non-whitespace byte
	indent int  // columns of leading whitespace
	blank  bool // the line is empty or whitespace only
}

func scanLine(raw []byte) lineInfo {
	li := lineInfo{raw: raw}
	col := 0
	i := 0
	for i < len(raw) {
		switch raw[i] {
		case ' ':
			col++
		case '\t':
			col += tabStop - col%tabStop
		default:
			li.offset, li.indent = i, col
			return li
		}
		i++
	}
	li.offset, li.indent, li.blank = i, col, true
	return li
}

// rest returns the line content after its leading whitespace.
func (li lineInfo) rest() []byte { return li.raw[li.offset:] }

// stripCols removes n columns of leading whitespace from raw. A tab straddling
// the boundary contributes spaces for its remaining columns, which are written
// into scratch; the returned slice may alias either scratch or raw.
func stripCols(raw []byte, n int, scratch []byte) ([]byte, []byte) {
	col := 0
	i := 0
	for i < len(raw) && col < n {
		switch raw[i] {
		case ' ':
			col++
		case '\t':
			col += tabStop - col%tabStop
		default:
			return raw[i:], scratch
		}
		i++
	}
	if col > n {
		scratch = append(scratch[:0], bytes.Repeat([]byte(" "), col-n)...)
		scratch = append(scratch, raw[i:]...)
		return scratch, scratch
	}
	return raw[i:], scratch
}

// isThematicBreak reports whether the line is a thematic break: three or more
// of the same marker, optionally separated by whitespace, and nothing else.
func isThematicBreak(li lineInfo) bool {
	if li.indent >= 4 || li.blank {
		return false
	}
	b := li.rest()
	marker := b[0]
	if marker != '*' && marker != '-' && marker != '_' {
		return false
	}
	count := 0
	for _, c := range b {
		switch c {
		case marker:
			count++
		case ' ', '\t':
		default:
			return false
		}
	}
	return count >= 3
}

// scanATX recognises an ATX heading and returns its level and content.
func scanATX(li lineInfo) (level int, content []byte, ok bool) {
	if li.indent >= 4 || li.blank {
		return 0, nil, false
	}
	b := li.rest()
	for level < len(b) && b[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, nil, false
	}
	b = b[level:]
	if len(b) > 0 && b[0] != ' ' && b[0] != '\t' {
		return 0, nil, false
	}
	b = bytes.Trim(b, " \t")
	// An optional closing sequence of hashes is not content.
	if end := len(b); end > 0 {
		i := end
		for i > 0 && b[i-1] == '#' {
			i--
		}
		if i == 0 {
			b = nil // the line is only hashes
		} else if i < end && (b[i-1] == ' ' || b[i-1] == '\t') {
			b = bytes.Trim(b[:i], " \t")
		}
	}
	return level, b, true
}

// fence describes an open code fence.
type fence struct {
	char   byte
	length int
	indent int
}

// scanFenceOpen recognises an opening code fence and its info string.
func scanFenceOpen(li lineInfo) (f fence, info []byte, ok bool) {
	if li.indent >= 4 || li.blank {
		return f, nil, false
	}
	b := li.rest()
	char := b[0]
	if char != '`' && char != '~' {
		return f, nil, false
	}
	n := 0
	for n < len(b) && b[n] == char {
		n++
	}
	if n < 3 {
		return f, nil, false
	}
	info = bytes.Trim(b[n:], " \t")
	// A backtick fence may not carry backticks in its info string, so that an
	// inline code span is not mistaken for one.
	if char == '`' && bytes.IndexByte(info, '`') >= 0 {
		return f, nil, false
	}
	return fence{char: char, length: n, indent: li.indent}, info, true
}

// closesFence reports whether the line is a valid closing fence for f.
func closesFence(li lineInfo, f fence) bool {
	if li.indent >= 4 || li.blank {
		return false
	}
	b := li.rest()
	if b[0] != f.char {
		return false
	}
	n := 0
	for n < len(b) && b[n] == f.char {
		n++
	}
	if n < f.length {
		return false
	}
	return len(bytes.Trim(b[n:], " \t")) == 0
}

// firstWord returns the leading word of an info string, which names the
// language for highlighting purposes (spec §8.7).
func firstWord(info []byte) []byte {
	if i := bytes.IndexAny(info, " \t"); i >= 0 {
		return info[:i]
	}
	return info
}

// setextUnderline recognises a Setext heading underline and returns its level.
// The line must consist of one run of equals signs or dashes, optionally
// followed by whitespace (spec §8.5).
func setextUnderline(li lineInfo) (level int, ok bool) {
	if li.indent >= 4 || li.blank {
		return 0, false
	}
	b := li.rest()
	c := b[0]
	if c != '=' && c != '-' {
		return 0, false
	}
	i := 0
	for i < len(b) && b[i] == c {
		i++
	}
	for ; i < len(b); i++ {
		if b[i] != ' ' && b[i] != '\t' {
			return 0, false
		}
	}
	if c == '=' {
		return 1, true
	}
	return 2, true
}
