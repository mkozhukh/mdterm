package mdterm

import (
	"bytes"
	"unicode/utf8"
)

// leafKind is the currently open leaf block, if any.
type leafKind uint8

const (
	leafNone leafKind = iota
	leafParagraph
	leafFencedCode
	leafIndentedCode
	leafHTML
	leafTable
)

// paraCompactAt is the retained-paragraph size above which the committed prefix
// is copied out instead of being kept alive by a reslice (spec §6.3).
const paraCompactAt = 4096

// parser turns complete logical lines into structural events (spec §8).
//
// Scope: the container stack of §8.1, the leaf blocks that need no lookahead,
// paragraphs with the commit frontier of §8.3, Setext headings, pipe tables off
// that same frontier, and full inline analysis of committed windows.
type parser struct {
	h handler

	stack  []container // open containers, innermost last (spec §8.1)
	leaf   leafKind
	fence  fence
	html   htmlKind // end condition of the open HTML block (spec §8.9)
	blanks int      // blank lines held inside an indented code block (spec §8.8)

	// Paragraph commit frontier (spec §8.3). para holds the bytes that have not
	// been emitted yet, with source line endings kept as newlines; prev is the
	// character just before them, which the inline flanking rules need.
	para    []byte
	emitted bool // some of this paragraph has already been committed
	prev    rune

	// Retained definitions, emitted only at end of input (spec §8.11, §10).
	links    []linkDef
	linkSeen map[string]bool
	notes    []footDef
	noteSeen map[string]bool

	// The open pipe table and the scratch buffers its rows are split with
	// (spec §8.10).
	tbl    tableParse
	aligns []tableAlign
	bounds []int
	cells  [][2]int

	inl     inlineParser
	scratch []byte // reused when a tab straddles a strip boundary
	codebuf []byte // reused to append the newline to a code line
}

func newParser(h handler) *parser {
	return &parser{h: h}
}

// begin opens the document block. It runs at session creation so the document is
// logically open even if no input ever arrives (spec §4.1).
func (p *parser) begin() error {
	return p.h.enterBlock(blockDocument, nil)
}

// line consumes one complete logical line, without its ending.
func (p *parser) line(raw []byte) error {
	rest, matched := p.matchPrefixes(raw)
	li := scanLine(rest)

	if matched == len(p.stack) {
		// Verbatim leaves consume the line whole while their containers hold.
		switch p.leaf {
		case leafFencedCode:
			if closesFence(li, p.fence) {
				return p.closeLeaf()
			}
			return p.emitCode(li, p.fence.indent)
		case leafIndentedCode:
			switch {
			case li.blank:
				// Held until later code proves it interior (spec §8.8).
				p.blanks++
				p.noteBlank()
				return nil
			case li.indent >= 4:
				return p.emitCode(li, 4)
			}
		case leafHTML:
			ends, includeLine := htmlBlockEnds(li, p.html)
			if ends && !includeLine {
				p.noteBlank()
				return p.closeLeaf()
			}
			if err := p.emitHTML(li.raw); err != nil {
				return err
			}
			if ends {
				return p.closeLeaf()
			}
			return nil
		}
	}

	// A new block may only interrupt a paragraph that belongs to the deepest
	// container the line still matches (CommonMark).
	interrupts := matched == len(p.stack) && p.leaf == leafParagraph
	if matched < len(p.stack) && p.leaf == leafParagraph && !li.blank && !startsBlock(li, false) {
		// Paragraph continuation text keeps the unmatched containers open.
		return p.paragraphLine(li)
	}

	if matched < len(p.stack) {
		if err := p.closeTo(matched); err != nil {
			return err
		}
	} else if p.leaf == leafIndentedCode || p.leaf == leafHTML {
		if err := p.closeLeaf(); err != nil {
			return err
		}
	}

	var err error
	if li, err = p.openContainers(li, interrupts); err != nil {
		return err
	}
	if li.blank {
		p.noteBlank()
		return p.closeLeaf()
	}
	// A leaf may not be a direct child of a list; only items may be.
	for len(p.stack) > 0 && p.stack[len(p.stack)-1].kind == ctList {
		if err := p.closeTo(len(p.stack) - 1); err != nil {
			return err
		}
	}
	return p.leafLine(li)
}

// leafLine classifies a line whose container context is already settled.
func (p *parser) leafLine(li lineInfo) error {
	if p.leaf == leafTable {
		// Any other block-level structure ends the table; everything else is
		// one more body row (spec §8.10).
		if !startsBlock(li, false) {
			return p.tableRow(li)
		}
		if err := p.closeLeaf(); err != nil {
			return err
		}
	}
	if p.leaf == leafParagraph {
		// Indented code cannot interrupt a paragraph, but one-line leaves can.
		if li.indent < 4 {
			// A Setext underline retypes the held text and outranks a thematic
			// break made of the same dashes (spec §8.5).
			if level, ok := setextUnderline(li); ok {
				return p.setextHeading(level)
			}
			// A delimiter row retypes the held header line (spec §8.10).
			if aligns, ok := scanDelimiterRow(li.rest(), p.aligns); ok {
				p.aligns = aligns
				if done, err := p.tableStart(aligns); done || err != nil {
					return err
				}
			}
			if start, err := p.startLeaf(li); start || err != nil {
				return err
			}
		}
		return p.paragraphLine(li)
	}
	if li.indent >= 4 {
		if err := p.h.enterBlock(blockCode, nil); err != nil {
			return err
		}
		p.leaf = leafIndentedCode
		return p.emitCode(li, 4)
	}
	if start, err := p.startLeaf(li); start || err != nil {
		return err
	}
	return p.paragraphLine(li)
}

// matchPrefixes consumes the prefixes of the open containers and reports how
// many of them this line still belongs to (spec §8.1).
func (p *parser) matchPrefixes(raw []byte) ([]byte, int) {
	rest := raw
	for i := range p.stack {
		c := &p.stack[i]
		li := scanLine(rest)
		switch c.kind {
		case ctQuote, ctAdmonition:
			if li.blank || li.indent >= 4 || li.rest()[0] != '>' {
				return rest, i
			}
			rest = stripQuoteMarker(li.rest())
		case ctList:
			// Lists are matched through their items.
		case ctItem:
			if li.blank {
				// A blank line stays inside the item; the leaf decides.
				rest = li.rest()
				continue
			}
			if li.indent < c.indent {
				return rest, i
			}
			rest = dropCols(rest, c.indent)
		}
	}
	return rest, len(p.stack)
}

// openContainers opens every container the line begins and returns what is left
// of it. Any open leaf closes before a container opens (spec §8.1).
func (p *parser) openContainers(li lineInfo, interrupts bool) (lineInfo, error) {
	for len(p.stack) < maxContainerDepth {
		// Blank lines and indented code start no container.
		if li.blank || li.indent >= 4 {
			return li, nil
		}
		if li.rest()[0] == '>' {
			if err := p.closeLeaf(); err != nil {
				return li, err
			}
			interrupts = false
			body := stripQuoteMarker(li.rest())
			if kind, ok := admonitionTag(body); ok {
				// The tag line is structural and has no body (spec §12.5).
				p.stack = append(p.stack, container{kind: ctAdmonition, admon: kind})
				if err := p.h.enterBlock(blockAdmonition, &blockDetail{Admon: kind}); err != nil {
					return li, err
				}
				return scanLine(nil), nil
			}
			p.stack = append(p.stack, container{kind: ctQuote})
			if err := p.h.enterBlock(blockQuote, nil); err != nil {
				return li, err
			}
			li = scanLine(body)
			continue
		}
		if isThematicBreak(li) {
			return li, nil
		}
		m, ok := scanListMarker(li)
		if !ok {
			return li, nil
		}
		// An item interrupts a paragraph only when it has content and, if
		// ordered, starts at one (CommonMark).
		if interrupts && (m.empty || (m.ordered && m.start != 1)) {
			return li, nil
		}
		if err := p.closeLeaf(); err != nil {
			return li, err
		}
		interrupts = false
		content := dropCols(li.raw[li.offset+m.width:], m.pad)
		var d blockDetail
		if checked, rest, ok := taskMarker(content); ok {
			d.Task, d.Checked, content = true, checked, rest
		}
		if err := p.openList(m); err != nil {
			return li, err
		}
		list := &p.stack[len(p.stack)-1]
		d.Loose, list.blank = list.blank, false
		p.stack = append(p.stack, container{kind: ctItem, indent: li.indent + m.width + m.pad})
		if err := p.h.enterBlock(blockItem, &d); err != nil {
			return li, err
		}
		li = scanLine(content)
	}
	return li, nil
}

// openList makes the innermost container a list matching m, reusing the open
// one when its kind and marker agree.
func (p *parser) openList(m listMarker) error {
	if n := len(p.stack); n > 0 && p.stack[n-1].kind == ctList {
		if c := p.stack[n-1]; c.ordered == m.ordered && c.delim == m.delim {
			return nil
		}
		if err := p.closeTo(n - 1); err != nil {
			return err
		}
	}
	p.stack = append(p.stack, container{kind: ctList, ordered: m.ordered, delim: m.delim})
	d := blockDetail{Marker: m.delim}
	k := blockUnorderedList
	if m.ordered {
		k, d.Start = blockOrderedList, m.start
	}
	return p.h.enterBlock(k, &d)
}

// closeTo closes the current leaf and every container above depth n.
func (p *parser) closeTo(n int) error {
	if err := p.closeLeaf(); err != nil {
		return err
	}
	for len(p.stack) > n {
		c := p.stack[len(p.stack)-1]
		p.stack = p.stack[:len(p.stack)-1]
		if err := p.h.leaveBlock(blockOf(c)); err != nil {
			return err
		}
	}
	return nil
}

// noteBlank records that a blank line separates the innermost list's items, so
// the next one is rendered loose (spec §8.6).
func (p *parser) noteBlank() {
	for i := len(p.stack) - 1; i >= 0; i-- {
		if p.stack[i].kind == ctList {
			p.stack[i].blank = true
			return
		}
	}
}

// startLeaf handles the leaves recognisable from a single line. It reports
// whether the line was consumed, closing any open leaf first.
func (p *parser) startLeaf(li lineInfo) (bool, error) {
	switch {
	case isThematicBreak(li):
		if err := p.closeLeaf(); err != nil {
			return true, err
		}
		if err := p.h.enterBlock(blockThematicBreak, nil); err != nil {
			return true, err
		}
		return true, p.h.leaveBlock(blockThematicBreak)

	default:
		if level, content, ok := scanATX(li); ok {
			if err := p.closeLeaf(); err != nil {
				return true, err
			}
			if err := p.h.enterBlock(blockHeading, &blockDetail{Level: level}); err != nil {
				return true, err
			}
			if err := p.inlineAll(content); err != nil {
				return true, err
			}
			return true, p.h.leaveBlock(blockHeading)
		}
		if k, ok := scanHTMLBlockStart(li, p.leaf == leafParagraph); ok {
			if err := p.closeLeaf(); err != nil {
				return true, err
			}
			if err := p.h.enterBlock(blockHTML, nil); err != nil {
				return true, err
			}
			p.html, p.leaf = k, leafHTML
			ends, includeLine := htmlBlockEnds(li, k)
			if !ends || includeLine {
				if err := p.emitHTML(li.raw); err != nil {
					return true, err
				}
			}
			if ends {
				return true, p.closeLeaf()
			}
			return true, nil
		}
		if f, info, ok := scanFenceOpen(li); ok {
			if err := p.closeLeaf(); err != nil {
				return true, err
			}
			d := blockDetail{
				FenceChar: f.char,
				Info:      string(info),
				Lang:      string(firstWord(info)),
			}
			if err := p.h.enterBlock(blockCode, &d); err != nil {
				return true, err
			}
			p.fence, p.leaf = f, leafFencedCode
			return true, nil
		}
	}
	return false, nil
}

// paragraphLine appends one line to the held paragraph window and commits
// whatever the arrival of that line has made safe.
func (p *parser) paragraphLine(li lineInfo) error {
	if p.leaf != leafParagraph {
		p.leaf = leafParagraph
		p.para = p.para[:0]
		p.emitted = false
		p.prev = 0
	} else {
		p.para = append(p.para, '\n')
	}
	p.para = append(p.para, li.rest()...)
	return p.commitParagraph()
}

// commitParagraph emits the prefix of the held window that no later line can
// reinterpret and discards it (spec §8.3, §6.3).
func (p *parser) commitParagraph() error {
	if !p.emitted && len(p.para) > 0 && p.para[0] == '[' {
		// The block may open with link-reference or footnote definitions, so
		// nothing of it commits until it closes (spec §8.11).
		return nil
	}
	p.inl.reset(p.para, p.prev, false)
	p.inl.run()
	nodes, end := p.inl.commit()
	if end <= 0 {
		return nil
	}
	if err := p.emitNodes(nodes); err != nil {
		return err
	}
	p.emitted = true
	p.prev, _ = utf8.DecodeLastRune(p.para[:end])
	if end >= paraCompactAt {
		p.para = append(p.para[:0], p.para[end:]...)
	} else {
		p.para = p.para[end:]
	}
	return nil
}

// closeParagraph flushes the retained tail. The paragraph enter event comes only
// now, so a leaf that turned out to be a heading never opened one (spec §8.4).
func (p *parser) closeParagraph() error {
	tail, emitted, prev := p.para, p.emitted, p.prev
	p.emitted, p.prev = false, 0
	defer func() { p.para = tail[:0] }()
	if !emitted && len(tail) > 0 && tail[0] == '[' {
		tail = p.consumeDefs(tail)
	}
	if !emitted && len(tail) == 0 {
		return nil
	}
	if err := p.h.enterBlock(blockParagraph, nil); err != nil {
		return err
	}
	if err := p.inlineWith(tail, prev); err != nil {
		return err
	}
	return p.h.leaveBlock(blockParagraph)
}

// setextHeading retypes the last held line as a heading. Earlier lines of the
// same paragraph stay paragraph content, which is the streaming compromise of
// spec §8.5 and §16.
func (p *parser) setextHeading(level int) error {
	buf, emitted, prev := p.para, p.emitted, p.prev
	p.leaf, p.emitted, p.prev = leafNone, false, 0
	defer func() { p.para = buf[:0] }()

	head := buf
	var tail []byte
	if nl := bytes.LastIndexByte(buf, '\n'); nl >= 0 {
		tail, head = buf[:nl], buf[nl+1:]
	}
	if !emitted && len(tail) > 0 && tail[0] == '[' {
		tail = p.consumeDefs(tail)
	}
	if emitted || len(tail) > 0 {
		if err := p.h.enterBlock(blockParagraph, nil); err != nil {
			return err
		}
		if err := p.inlineWith(tail, prev); err != nil {
			return err
		}
		if err := p.h.leaveBlock(blockParagraph); err != nil {
			return err
		}
	}
	if err := p.h.enterBlock(blockHeading, &blockDetail{Level: level}); err != nil {
		return err
	}
	if err := p.inlineAll(head); err != nil {
		return err
	}
	return p.h.leaveBlock(blockHeading)
}

// inlineAll resolves a complete leaf's text and emits it.
func (p *parser) inlineAll(text []byte) error { return p.inlineWith(text, 0) }

func (p *parser) inlineWith(text []byte, prev rune) error {
	if len(text) == 0 {
		return nil
	}
	p.inl.reset(text, prev, true)
	p.inl.run()
	return p.emitNodes(p.inl.collect())
}

// emitNodes walks resolved inline nodes and reports them as events (spec §7).
func (p *parser) emitNodes(nodes []inode) error {
	for i := range nodes {
		n := &nodes[i]
		if !n.isSpan {
			if n.tkind == textNormal && len(n.text) == 0 {
				continue
			}
			if err := p.h.text(n.tkind, n.text); err != nil {
				return err
			}
			continue
		}
		d := n.detail
		if err := p.h.enterSpan(n.span, &d); err != nil {
			return err
		}
		if err := p.emitNodes(n.kids); err != nil {
			return err
		}
		if err := p.h.leaveSpan(n.span); err != nil {
			return err
		}
	}
	return nil
}

// emitCode emits one code line, stripping indent columns of leading whitespace
// and keeping the newline in the payload (spec §8.7).
func (p *parser) emitCode(li lineInfo, indent int) error {
	for ; p.blanks > 0; p.blanks-- {
		if err := p.h.text(textCode, []byte("\n")); err != nil {
			return err
		}
	}
	content, scratch := stripCols(li.raw, indent, p.scratch)
	p.scratch = scratch
	p.codebuf = append(append(p.codebuf[:0], content...), '\n')
	return p.h.text(textCode, p.codebuf)
}

// emitHTML emits one raw HTML line, newline included (spec §8.9).
func (p *parser) emitHTML(line []byte) error {
	p.codebuf = append(append(p.codebuf[:0], line...), '\n')
	return p.h.text(textHTML, p.codebuf)
}

// closeLeaf closes the open leaf, if any.
func (p *parser) closeLeaf() error {
	leaf := p.leaf
	p.leaf = leafNone
	switch leaf {
	case leafParagraph:
		return p.closeParagraph()
	case leafFencedCode, leafIndentedCode:
		// Trailing blank lines are not part of an indented code block.
		p.blanks = 0
		return p.h.leaveBlock(blockCode)
	case leafHTML:
		p.html = htmlNone
		return p.h.leaveBlock(blockHTML)
	case leafTable:
		return p.closeTable()
	}
	return nil
}

// finish closes everything still open (spec §10).
func (p *parser) finish() error {
	if err := p.closeTo(0); err != nil {
		return err
	}
	if err := p.emitFootnotes(); err != nil {
		return err
	}
	if err := p.emitReferences(); err != nil {
		return err
	}
	return p.h.leaveBlock(blockDocument)
}
