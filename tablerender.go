package mdterm

import (
	"strconv"
	"strings"
)

// Table presentation (spec §14).
//
// Cells are rendered into buffers rather than to the sink, because a column's
// width is only known once every row that shares it has arrived. Rows are drawn
// as they close; a row that widens a column repaints the table's own region and
// nothing else.

const (
	// maxRepaints caps the full redraws one table may cost (spec §14.5).
	maxRepaints = 50

	// maxCellBytes bounds one rendered cell defensively (spec §18.2).
	maxCellBytes = 1 << 16

	// maxTableRows bounds the rows retained for repainting. Past it the table
	// keeps streaming at the widths already on screen (spec §17, §18.2).
	maxTableRows = 4096

	tableBarChar  = "│"
	tableFillChar = "─"
	cellPadding   = 2 // one space on each side of the content
)

// tableCol is one column's measurements, all in display columns.
type tableCol struct {
	natural  int // widest cell seen, plus padding
	minPref  int // longest unbreakable run, plus padding
	rendered int // width the currently visible table was drawn at
	align    tableAlign
}

// tableRender is the renderer's state for the open table.
type tableRender struct {
	cols   []tableCol
	head   [][]string // rendered header rows
	body   [][]string // rendered body rows
	row    []string   // cells of the row under construction
	inHead bool

	drawn    int // terminal lines the visible table occupies
	repaints int

	want []int // scratch for the width computation
}

// openCell starts buffering one cell. Header cells declare their column and
// carry the header style (spec §14.1).
func (r *renderer) openCell(head bool, d *blockDetail) error {
	t := r.tbl
	if t == nil {
		return nil
	}
	if head && len(t.cols) < maxTableCols {
		a := alignNone
		if d != nil {
			a = d.Align
		}
		t.cols = append(t.cols, tableCol{align: a})
	}
	r.cellBuf = r.cellBuf[:0]
	r.inCell = true
	if head {
		return r.openIso(r.theme.TableHeader)
	}
	return nil
}

func (r *renderer) closeCell(head bool) error {
	t := r.tbl
	if t == nil {
		return nil
	}
	if head {
		if err := r.closeIso(); err != nil {
			return err
		}
	}
	r.inCell = false
	t.row = append(t.row, string(r.cellBuf))
	r.cellBuf = r.cellBuf[:0]
	return nil
}

// cellAppend collects redirected output, bounded so one runaway cell cannot
// grow without limit (spec §18.2).
func (r *renderer) cellAppend(b []byte) {
	if len(r.cellBuf)+len(b) > maxCellBytes {
		return
	}
	r.cellBuf = append(r.cellBuf, b...)
}

// closeRow measures a finished row and, for a body row, draws it.
func (r *renderer) closeRow() error {
	t := r.tbl
	if t == nil {
		return nil
	}
	row := t.row
	t.row = nil
	for i, cell := range row {
		if i >= len(t.cols) {
			break
		}
		c := &t.cols[i]
		if w := displayWidth(cell) + cellPadding; w > c.natural {
			c.natural = w
		}
		m := minRunWidth(cell) + cellPadding
		if m < 3 {
			m = 3
		}
		if m > c.minPref {
			c.minPref = m
		}
	}
	if t.inHead {
		t.head = append(t.head, row)
		return nil
	}
	if len(t.body) >= maxTableRows {
		// Too many rows to redraw: freeze the widths and keep appending.
		t.repaints = maxRepaints
	} else {
		t.body = append(t.body, row)
	}
	return r.growRow(row)
}

// drawHead emits the top border, the header lines, and the header separator as
// soon as the head closes (spec §14.5).
func (r *renderer) drawHead() error {
	t := r.tbl
	if t == nil {
		return nil
	}
	t.inHead = false
	r.layout()
	if err := r.tableLine(r.borderLine("┌", "┬", "┐")); err != nil {
		return err
	}
	for _, row := range t.head {
		if err := r.drawRow(row); err != nil {
			return err
		}
	}
	return r.tableLine(r.borderLine("├", "┼", "┤"))
}

// growRow appends a body row, repainting the table first if the row widened a
// column. Past the repaint cap later rows are appended at the widths already on
// screen (spec §14.5).
func (r *renderer) growRow(row []string) error {
	t := r.tbl
	if r.layout() && t.repaints < maxRepaints {
		t.repaints++
		return r.repaint()
	}
	return r.drawRow(row)
}

// repaint rewinds over the table's own lines, clears them, and redraws every
// stored row at the new widths. Nothing outside the table is touched.
func (r *renderer) repaint() error {
	t := r.tbl
	if t.drawn > 0 {
		if err := r.writeStyle("\x1b[" + strconv.Itoa(t.drawn) + "A\r\x1b[J"); err != nil {
			return err
		}
		t.drawn = 0
	}
	if err := r.tableLine(r.borderLine("┌", "┬", "┐")); err != nil {
		return err
	}
	for _, row := range t.head {
		if err := r.drawRow(row); err != nil {
			return err
		}
	}
	if err := r.tableLine(r.borderLine("├", "┼", "┤")); err != nil {
		return err
	}
	for _, row := range t.body {
		if err := r.drawRow(row); err != nil {
			return err
		}
	}
	return nil
}

// closeTable draws the bottom border and releases the table's rows (spec §14.5).
func (r *renderer) closeTable() error {
	t := r.tbl
	if t == nil {
		return nil
	}
	if len(t.cols) > 0 {
		if err := r.tableLine(r.borderLine("└", "┴", "┘")); err != nil {
			return err
		}
	}
	r.tbl = nil
	r.arm()
	return nil
}

// layout recomputes the rendered column widths and reports whether they changed,
// which is what forces a repaint (spec §14.3).
func (r *renderer) layout() bool {
	t := r.tbl
	n := len(t.cols)
	if n == 0 {
		return false
	}
	if cap(t.want) < n {
		t.want = make([]int, n)
	}
	want := t.want[:n]

	total := n + 1
	for i := range t.cols {
		total += t.cols[i].natural
		want[i] = t.cols[i].natural
	}
	if avail := r.tableAvail(); avail > 0 && total > avail {
		fitColumns(t.cols, want, avail-(n+1))
	}

	changed := false
	for i := range t.cols {
		if t.cols[i].rendered != want[i] {
			changed = true
			t.cols[i].rendered = want[i]
		}
	}
	return changed
}

// fitColumns distributes content columns among the columns, giving each its
// minimum preferred width first and sharing what is left in proportion to the
// room each column still has. If even the minima do not fit, natural widths are
// left alone rather than producing invalid geometry (spec §14.3).
func fitColumns(cols []tableCol, want []int, content int) {
	n := len(cols)
	minSum, roomSum := 0, 0
	for i := range cols {
		m := cols[i].minPref
		if m > cols[i].natural {
			m = cols[i].natural
		}
		want[i] = m
		minSum += m
		roomSum += cols[i].natural - m
	}
	if content < minSum {
		for i := range cols {
			want[i] = cols[i].natural
		}
		return
	}
	extra, used := content-minSum, minSum
	for i := range cols {
		room := cols[i].natural - want[i]
		add := 0
		if roomSum > 0 {
			add = extra * room / roomSum
		}
		if add > room {
			add = room
		}
		want[i] += add
		used += add
	}
	// Hand out what integer division left over, from the left.
	for i := 0; i < n && used < content; i++ {
		if want[i] < cols[i].natural {
			want[i]++
			used++
		}
	}
}

// tableAvail reports the display columns a table may use, which is the terminal
// width less whatever container prefix each of its lines carries. Zero means no
// limit (spec §14.3).
func (r *renderer) tableAvail() int {
	if r.width <= 0 {
		return 0
	}
	w := r.width - r.prefixWidth()
	if w < 4 {
		return 0
	}
	return w
}

func (r *renderer) prefixWidth() int {
	n := 0
	for _, p := range r.prefix {
		n += displayWidth(p.text)
	}
	return n
}

// borderLine builds one horizontal rule with the given corner and junction
// characters.
func (r *renderer) borderLine(left, mid, right string) string {
	var b strings.Builder
	b.WriteString(r.theme.TableBorder.On)
	b.WriteString(left)
	for i := range r.tbl.cols {
		if i > 0 {
			b.WriteString(mid)
		}
		b.WriteString(strings.Repeat(tableFillChar, r.tbl.cols[i].rendered))
	}
	b.WriteString(right)
	b.WriteString(r.theme.TableBorder.Off)
	return b.String()
}

// drawRow renders one row, which is as tall as its most wrapped cell. Shorter
// cells contribute blank padded slices (spec §14.4).
func (r *renderer) drawRow(row []string) error {
	t := r.tbl
	n := len(t.cols)
	if n == 0 {
		return nil
	}
	slices := make([][]string, n)
	height := 1
	for i := 0; i < n; i++ {
		cell := ""
		if i < len(row) {
			cell = row[i]
		}
		slices[i] = wrapCell(cell, contentWidth(t.cols[i].rendered))
		if len(slices[i]) > height {
			height = len(slices[i])
		}
	}
	bar := r.theme.TableBorder.On + tableBarChar + r.theme.TableBorder.Off
	for line := 0; line < height; line++ {
		var b strings.Builder
		b.WriteString(bar)
		for i := 0; i < n; i++ {
			s := ""
			if line < len(slices[i]) {
				s = slices[i][line]
			}
			b.WriteString(" ")
			b.WriteString(padSlice(s, contentWidth(t.cols[i].rendered), t.cols[i].align))
			b.WriteString(" ")
			b.WriteString(bar)
		}
		if err := r.tableLine(b.String()); err != nil {
			return err
		}
	}
	return nil
}

// contentWidth is the room left inside a column once its padding is removed.
func contentWidth(w int) int {
	if w -= cellPadding; w > 0 {
		return w
	}
	return 0
}

// tableLine emits one prepared table line, prefixed like any other displayed
// line, and counts it towards the region a repaint rewinds over.
func (r *renderer) tableLine(s string) error {
	if err := r.beginContent(); err != nil {
		return err
	}
	if err := r.writeRaw(s); err != nil {
		return err
	}
	if err := r.writeString("\n"); err != nil {
		return err
	}
	if r.tbl != nil {
		r.tbl.drawn++
	}
	return nil
}
