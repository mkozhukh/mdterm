package mdterm

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Terminal presentation of block structure (spec §12).
//
// enterBlock and leaveBlock are the whole block protocol: each dispatches one
// event kind to the handler that presents it. Those handlers write through the
// line machinery of render.go, so no block manages a line ending or a container
// prefix of its own.

// listFrame is one open list level and its running number (spec §12.6).
type listFrame struct {
	ordered bool
	delim   byte
	n       int
}

func (r *renderer) enterBlock(k blockKind, d *blockDetail) error {
	switch k {
	case blockDocument:
		return nil

	case blockParagraph:
		return r.beginContent()

	case blockHeading:
		return r.enterHeading(d)

	case blockQuote:
		return r.enterQuote()

	case blockAdmonition:
		return r.enterAdmonition(d)

	case blockUnorderedList, blockOrderedList:
		return r.enterList(k, d)

	case blockItem:
		return r.enterItem(d)

	case blockTable:
		r.tbl = &tableRender{}
		return nil

	case blockTableHead:
		if r.tbl != nil {
			r.tbl.inHead = true
		}
		return nil

	case blockTableRow:
		if r.tbl != nil {
			r.tbl.row = nil
		}
		return nil

	case blockTableHeadCell:
		return r.openCell(true, d)

	case blockTableCell:
		return r.openCell(false, d)

	case blockHTML:
		// Nothing is emitted yet: the scanner may hide the whole block, and a
		// prefix written now would leave an empty prefixed line behind.
		return nil

	case blockFootnoteSection:
		return r.sectionHeading("Footnotes")

	case blockRefSection:
		r.inRefs = true
		return r.sectionHeading("References")

	case blockFootnoteDef:
		return r.enterFootnoteDef(d)

	case blockThematicBreak:
		return r.enterThematicBreak()

	case blockCode:
		return r.enterCode(d)
	}
	return nil
}

// enterHeading opens the heading's block style, which stays in effect until the
// heading closes.
func (r *renderer) enterHeading(d *blockDetail) error {
	if err := r.beginContent(); err != nil {
		return err
	}
	level := 1
	if d != nil && d.Level > 0 {
		level = d.Level
	}
	st := r.theme.Heading
	if level == 1 {
		st = r.theme.Heading1
	}
	r.styles.pushBlock(st)
	if err := r.writeStyle(st.On); err != nil {
		return err
	}
	// Level one carries no visible hash prefix (spec §12.2).
	if level > 1 {
		return r.writeString(strings.Repeat("#", level) + " ")
	}
	return nil
}

// enterQuote joins the quote bar to the line prefix. The separator before a
// quote belongs outside it, so it flushes before the bar joins (spec §11.4,
// §12.4).
func (r *renderer) enterQuote() error {
	if err := r.flushSeparator(); err != nil {
		return err
	}
	part := prefixPart{style: r.theme.Quote, text: quoteBar, bar: true}
	// A quote opening on a list item's marker line takes its bar there, since
	// the line has already begun.
	if !r.atLineStart {
		if err := r.writePart(part); err != nil {
			return err
		}
	}
	r.pushPrefix(part)
	return nil
}

// enterAdmonition writes the type label on a line of its own and then joins a
// bar in the type's style to the line prefix (spec §12.4).
func (r *renderer) enterAdmonition(d *blockDetail) error {
	kind := ""
	if d != nil {
		kind = d.Admon
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	st := r.theme.admonitionStyle(kind)
	if err := r.styled(st, "["+kind+"]"); err != nil {
		return err
	}
	if err := r.reapply(); err != nil {
		return err
	}
	if err := r.writeString("\n"); err != nil {
		return err
	}
	r.pushPrefix(prefixPart{style: st, text: quoteBar, bar: true})
	return nil
}

// enterList opens one list level and its running number (spec §12.6).
func (r *renderer) enterList(k blockKind, d *blockDetail) error {
	// Only an outermost list separates from what came before; a nested one
	// starts on the next line of its item.
	if len(r.lists) == 0 {
		if err := r.flushSeparator(); err != nil {
			return err
		}
	}
	// A list nested directly on its parent's marker line stays there.
	if !r.afterMarker {
		if err := r.newline(); err != nil {
			return err
		}
	}
	f := listFrame{ordered: k == blockOrderedList, n: 1}
	if d != nil {
		f.delim = d.Marker
		if f.ordered {
			f.n = d.Start
		}
	}
	r.lists = append(r.lists, f)
	return nil
}

// enterItem writes an item's marker and indents the rest of its lines past it
// (spec §12.6).
func (r *renderer) enterItem(d *blockDetail) error {
	// Tight items absorb the separator their paragraph armed; loose ones let it
	// through, which is the late looseness of spec §8.6.
	if d == nil || !d.Loose {
		r.pending = false
	}
	if !r.afterMarker {
		if err := r.newline(); err != nil {
			return err
		}
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	mark := r.itemMarker(d)
	if err := r.styled(r.theme.ListMark, mark); err != nil {
		return err
	}
	if err := r.reapply(); err != nil {
		return err
	}
	r.pushPrefix(prefixPart{text: strings.Repeat(" ", markWidth(mark))})
	r.afterMarker = true
	return nil
}

// enterFootnoteDef writes the label that a definition's body follows
// (spec §12.9).
func (r *renderer) enterFootnoteDef(d *blockDetail) error {
	label := ""
	if d != nil {
		label = d.Label
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	if err := r.styled(r.theme.Footnote, "["+label+"] "); err != nil {
		return err
	}
	return r.reapply()
}

// enterThematicBreak draws the rule of spec §12.3.
func (r *renderer) enterThematicBreak() error {
	if err := r.beginContent(); err != nil {
		return err
	}
	return r.styled(r.theme.Rule, strings.Repeat(ruleChar, ruleWidth))
}

// enterCode opens a code block, arming the highlighter and showing the language
// word on a line of its own when there is one (spec §12.7).
func (r *renderer) enterCode(d *blockDetail) error {
	if err := r.beginContent(); err != nil {
		return err
	}
	r.inCode, r.codeEmpty = true, true
	lang := ""
	if d != nil {
		lang = d.Lang
	}
	r.hl.start(lang)
	if lang == "" {
		return nil
	}
	if err := r.styled(r.theme.CodeLang, lang); err != nil {
		return err
	}
	return r.writeString("\n")
}

func (r *renderer) leaveBlock(k blockKind) error {
	switch k {
	case blockDocument:
		// The armed separator is never flushed at end of input (spec §11.4).
		return nil

	case blockParagraph:
		return r.endBlock()

	case blockHeading:
		if err := r.closeBlockStyle(); err != nil {
			return err
		}
		return r.endBlock()

	case blockQuote, blockAdmonition:
		if err := r.newline(); err != nil {
			return err
		}
		r.popPrefix()
		r.arm()
		return nil

	case blockUnorderedList, blockOrderedList:
		if n := len(r.lists); n > 0 {
			r.lists = r.lists[:n-1]
		}
		if len(r.lists) == 0 {
			r.arm()
		}
		return nil

	case blockItem:
		if err := r.newline(); err != nil {
			return err
		}
		r.popPrefix()
		return nil

	case blockFootnoteDef:
		return r.newline()

	case blockFootnoteSection:
		return r.endBlock()

	case blockRefSection:
		if err := r.refFlush(); err != nil {
			return err
		}
		r.inRefs = false
		return r.endBlock()

	case blockTableHeadCell:
		return r.closeCell(true)

	case blockTableCell:
		return r.closeCell(false)

	case blockTableRow:
		return r.closeRow()

	case blockTableHead:
		return r.drawHead()

	case blockTable:
		return r.closeTable()

	case blockHTML:
		if err := r.htmlFinish(); err != nil {
			return err
		}
		return r.endBlock()

	case blockThematicBreak:
		return r.endBlock()

	case blockCode:
		return r.leaveCode()
	}
	return nil
}

// leaveCode closes a code block, giving an empty one a visible marker so that it
// does not vanish altogether (spec §12.7).
func (r *renderer) leaveCode() error {
	if err := r.hl.finish(r); err != nil {
		return err
	}
	if r.codeEmpty {
		if err := r.beginContent(); err != nil {
			return err
		}
		if err := r.styled(r.theme.CodeBlock, emptyCodeMarker); err != nil {
			return err
		}
	}
	r.inCode = false
	return r.endBlock()
}

// itemMarker returns the visible marker for a list item and advances the
// ordered counter, which belongs to the list even for task items (spec §12.6).
func (r *renderer) itemMarker(d *blockDetail) string {
	num := ""
	if n := len(r.lists); n > 0 && r.lists[n-1].ordered {
		f := &r.lists[n-1]
		delim := f.delim
		if delim != '.' && delim != ')' {
			delim = '.'
		}
		num = strconv.Itoa(f.n) + string(delim) + " "
		f.n++
	}
	switch {
	case d != nil && d.Task && d.Checked:
		return taskChecked
	case d != nil && d.Task:
		return taskUnchecked
	case num != "":
		return num
	}
	return bulletMark
}

// markWidth measures a marker in display columns. Markers are plain text, so
// counting runes is enough here.
func markWidth(s string) int { return utf8.RuneCountInString(s) }

// sectionHeading opens a deferred section with a blank line and its heading
// (spec §12.9).
func (r *renderer) sectionHeading(name string) error {
	r.arm()
	if err := r.beginContent(); err != nil {
		return err
	}
	if err := r.styled(r.theme.Heading, name); err != nil {
		return err
	}
	if err := r.reapply(); err != nil {
		return err
	}
	return r.writeString("\n")
}
