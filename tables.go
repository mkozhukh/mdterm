package mdterm

import "bytes"

// Pipe tables (spec §8.10).
//
// A table is recognised off the paragraph frontier: the held window must be
// exactly one uncommitted line, and the line that arrives must be a valid
// delimiter row with the same number of cells. Everything after that streams row
// by row, so a table renders as it grows.

// maxTableCols bounds the declared column count defensively (spec §18.2).
const maxTableCols = 256

// tableAlign is a column's alignment, taken from the delimiter row.
type tableAlign uint8

const (
	alignNone tableAlign = iota
	alignLeft
	alignCenter
	alignRight
)

var alignNames = [...]string{
	alignNone:   "",
	alignLeft:   "left",
	alignCenter: "center",
	alignRight:  "right",
}

func (a tableAlign) String() string {
	if int(a) < len(alignNames) {
		return alignNames[a]
	}
	return "align?"
}

// tableParse is the parser's state for the open table.
type tableParse struct {
	aligns []tableAlign
	body   bool // the body container has been opened
}

// scanDelimiterRow recognises a table delimiter row and returns one alignment
// per column. A row without a pipe is not one, which is what leaves a Setext
// underline of dashes its own meaning.
func scanDelimiterRow(row []byte, buf []tableAlign) ([]tableAlign, bool) {
	if bytes.IndexByte(row, '|') < 0 {
		return nil, false
	}
	segs := bytes.Split(bytes.Trim(row, " \t"), []byte("|"))
	// The leading and trailing pipes are optional.
	if len(segs) > 1 && len(bytes.Trim(segs[0], " \t")) == 0 {
		segs = segs[1:]
	}
	if len(segs) > 1 && len(bytes.Trim(segs[len(segs)-1], " \t")) == 0 {
		segs = segs[:len(segs)-1]
	}
	if len(segs) == 0 || len(segs) > maxTableCols {
		return nil, false
	}
	buf = buf[:0]
	for _, seg := range segs {
		a, ok := delimiterCell(seg)
		if !ok {
			return nil, false
		}
		buf = append(buf, a)
	}
	return buf, true
}

// delimiterCell reads one delimiter cell: a run of dashes with optional colons
// marking the alignment.
func delimiterCell(b []byte) (tableAlign, bool) {
	b = bytes.Trim(b, " \t")
	if len(b) == 0 {
		return alignNone, false
	}
	left := b[0] == ':'
	if left {
		b = b[1:]
	}
	right := len(b) > 0 && b[len(b)-1] == ':'
	if right {
		b = b[:len(b)-1]
	}
	if len(b) == 0 {
		return alignNone, false
	}
	for _, c := range b {
		if c != '-' {
			return alignNone, false
		}
	}
	switch {
	case left && right:
		return alignCenter, true
	case left:
		return alignLeft, true
	case right:
		return alignRight, true
	}
	return alignNone, true
}

// cellRanges splits a row into cell byte ranges. The separators are the pipes
// that survive inline analysis, so an escaped pipe and a pipe inside a resolved
// construct are content rather than a boundary (spec §8.10). Cell edges are
// trimmed of whitespace.
func (p *parser) cellRanges(row []byte) [][2]int {
	p.inl.reset(row, 0, true)
	p.inl.run()
	nodes := p.inl.collect()

	p.bounds = p.bounds[:0]
	for i := range nodes {
		n := &nodes[i]
		stop := len(row)
		if i+1 < len(nodes) {
			stop = nodes[i+1].start
		}
		// Only verbatim source text can hold a separator: a span is atomic, and
		// an escape or entity node covers more source than it carries.
		if n.isSpan || n.tkind != textNormal || len(n.text) != stop-n.start {
			continue
		}
		for j := 0; j < len(n.text); j++ {
			if n.text[j] == '|' {
				p.bounds = append(p.bounds, n.start+j)
			}
		}
	}

	p.cells = p.cells[:0]
	from := 0
	for _, at := range p.bounds {
		p.cells = append(p.cells, trimRange(row, from, at))
		from = at + 1
	}
	p.cells = append(p.cells, trimRange(row, from, len(row)))

	// The leading and trailing pipes are optional.
	if len(p.cells) > 1 && p.cells[0][0] == p.cells[0][1] {
		p.cells = p.cells[1:]
	}
	if n := len(p.cells); n > 1 && p.cells[n-1][0] == p.cells[n-1][1] {
		p.cells = p.cells[:n-1]
	}
	return p.cells
}

// trimRange narrows a byte range to its non-whitespace content.
func trimRange(row []byte, from, to int) [2]int {
	for from < to && (row[from] == ' ' || row[from] == '\t') {
		from++
	}
	for to > from && (row[to-1] == ' ' || row[to-1] == '\t') {
		to--
	}
	return [2]int{from, to}
}

// tableStart retypes the held paragraph line as a table header. It reports
// whether the retyping happened; a mismatched column count leaves the line an
// ordinary paragraph (spec §8.10).
func (p *parser) tableStart(aligns []tableAlign) (bool, error) {
	// Only a single uncommitted line may become a header: a paragraph with
	// earlier committed lines cannot be retyped.
	if p.emitted || len(p.para) == 0 || bytes.IndexByte(p.para, '\n') >= 0 {
		return false, nil
	}
	head := p.cellRanges(p.para)
	if len(head) != len(aligns) {
		return false, nil
	}

	p.leaf = leafTable
	p.tbl.body = false
	p.tbl.aligns = append(p.tbl.aligns[:0], aligns...)
	p.emitted, p.prev = false, 0

	if err := p.h.enterBlock(blockTable, nil); err != nil {
		return true, err
	}
	if err := p.h.enterBlock(blockTableHead, nil); err != nil {
		return true, err
	}
	if err := p.emitRow(blockTableHeadCell, p.para, head); err != nil {
		return true, err
	}
	if err := p.h.leaveBlock(blockTableHead); err != nil {
		return true, err
	}
	p.para = p.para[:0]
	return true, nil
}

// tableRow emits one body row, opening the body container on the first one.
func (p *parser) tableRow(li lineInfo) error {
	row := li.rest()
	cells := p.cellRanges(row)
	if !p.tbl.body {
		if err := p.h.enterBlock(blockTableBody, nil); err != nil {
			return err
		}
		p.tbl.body = true
	}
	return p.emitRow(blockTableCell, row, cells)
}

// emitRow emits one row through the declared column count: missing cells are
// empty and extra cells are ignored (spec §8.10).
func (p *parser) emitRow(cell blockKind, row []byte, cells [][2]int) error {
	if err := p.h.enterBlock(blockTableRow, nil); err != nil {
		return err
	}
	for i, a := range p.tbl.aligns {
		if err := p.h.enterBlock(cell, &blockDetail{Align: a}); err != nil {
			return err
		}
		if i < len(cells) {
			if err := p.inlineAll(row[cells[i][0]:cells[i][1]]); err != nil {
				return err
			}
		}
		if err := p.h.leaveBlock(cell); err != nil {
			return err
		}
	}
	return p.h.leaveBlock(blockTableRow)
}

// closeTable closes the body, if one opened, and the table itself.
func (p *parser) closeTable() error {
	if p.tbl.body {
		p.tbl.body = false
		if err := p.h.leaveBlock(blockTableBody); err != nil {
			return err
		}
	}
	return p.h.leaveBlock(blockTable)
}
