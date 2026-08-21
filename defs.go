package mdterm

import (
	"bytes"
	"strings"
)

// Link-reference and footnote definitions (spec §8.11, §9.7).
//
// Definitions are consumed from the start of a closing block and never render
// at their source position. They are copied out of the input buffer, because
// they are only emitted at end of input, long after that buffer is reclaimed
// (spec §6.3, §10).

// maxDefs bounds the retained definition tables defensively (spec §18.2).
const maxDefs = 4096

type linkDef struct {
	label, dest, title string
}

type footDef struct {
	label, body string
}

// normalizeLabel folds a label for duplicate detection: case is ignored and
// internal whitespace collapses to one space (spec §8.11).
func normalizeLabel(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// addLinkDef and addFootnote keep the first definition for a normalized label.
func (p *parser) addLinkDef(label, dest, title string) {
	norm := normalizeLabel(label)
	if norm == "" || len(p.links) >= maxDefs {
		return
	}
	if p.linkSeen == nil {
		p.linkSeen = make(map[string]bool)
	}
	if p.linkSeen[norm] {
		return
	}
	p.linkSeen[norm] = true
	p.links = append(p.links, linkDef{label: label, dest: dest, title: title})
}

func (p *parser) addFootnote(label, body string) {
	norm := normalizeLabel(label)
	if norm == "" || len(p.notes) >= maxDefs {
		return
	}
	if p.noteSeen == nil {
		p.noteSeen = make(map[string]bool)
	}
	if p.noteSeen[norm] {
		return
	}
	p.noteSeen[norm] = true
	p.notes = append(p.notes, footDef{label: label, body: body})
}

// consumeDefs pulls the definitions off the front of a block that is closing
// and returns whatever is left of it (spec §8.11).
func (p *parser) consumeDefs(buf []byte) []byte {
	for len(buf) > 1 && buf[0] == '[' {
		var rest []byte
		var ok bool
		if buf[1] == '^' {
			rest, ok = p.footnoteDef(buf)
		} else {
			rest, ok = p.linkDef(buf)
		}
		if !ok {
			return buf
		}
		buf = rest
	}
	return buf
}

// footnoteDef consumes "[^label]: body". The body runs to the next definition
// or to the end of the block, which is the streaming reading of CommonMark's
// indented continuation rule: paragraph lines arrive with their indentation
// already removed.
func (p *parser) footnoteDef(buf []byte) ([]byte, bool) {
	end := bytes.IndexByte(buf, ']')
	if end < 3 {
		return nil, false
	}
	label := buf[2:end]
	if bytes.ContainsAny(label, " \t\n[") {
		return nil, false
	}
	i := end + 1
	if i >= len(buf) || buf[i] != ':' {
		return nil, false
	}
	i++
	if i < len(buf) && (buf[i] == ' ' || buf[i] == '\t') {
		i++
	}

	body, rest := buf[i:], []byte(nil)
	for j := 0; ; {
		nl := bytes.IndexByte(body[j:], '\n')
		if nl < 0 {
			break
		}
		next := j + nl + 1
		if next < len(body) && startsDefinition(body[next:]) {
			body, rest = body[:j+nl], body[next:]
			break
		}
		j = next
	}
	p.addFootnote(string(label), string(body))
	return rest, true
}

// startsDefinition reports whether a line begins "[label]:".
func startsDefinition(b []byte) bool {
	if len(b) == 0 || b[0] != '[' {
		return false
	}
	line := b
	if nl := bytes.IndexByte(b, '\n'); nl >= 0 {
		line = b[:nl]
	}
	i := bytes.IndexByte(line, ']')
	return i > 1 && i+1 < len(line) && line[i+1] == ':'
}

// linkDef consumes "[label]: destination" with an optional title, either of
// which may sit on a following line (spec §8.11).
func (p *parser) linkDef(buf []byte) ([]byte, bool) {
	end, label, ok := parseLabel(buf, 0)
	if !ok || strings.TrimSpace(label) == "" {
		return nil, false
	}
	i := end
	if i >= len(buf) || buf[i] != ':' {
		return nil, false
	}
	i = skipDefSpace(buf, i+1)
	dest, i, ok := parseDefDest(buf, i)
	if !ok {
		return nil, false
	}

	// A title only belongs to the definition when nothing else follows it on
	// its line; otherwise the line is ordinary paragraph text after all.
	title := ""
	if j := skipDefSpace(buf, i); j > i || i >= len(buf) {
		if t, k, ok := parseDefTitle(buf, j); ok {
			if k = skipInlineSpace(buf, k); k >= len(buf) || buf[k] == '\n' {
				title, i = t, k
			}
		}
	}
	i = skipInlineSpace(buf, i)
	if i < len(buf) {
		if buf[i] != '\n' {
			return nil, false
		}
		i++
	}
	p.addLinkDef(label, dest, title)
	return buf[i:], true
}

// skipInlineSpace skips spaces and tabs but no line ending.
func skipInlineSpace(b []byte, i int) int {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	return i
}

// skipDefSpace skips whitespace including at most one line ending, which is
// how a definition may continue on the next line.
func skipDefSpace(b []byte, i int) int {
	newlines := 0
	for i < len(b) {
		switch b[i] {
		case ' ', '\t':
		case '\n':
			if newlines > 0 {
				return i
			}
			newlines++
		default:
			return i
		}
		i++
	}
	return i
}

// parseDefDest reads a definition destination, bracketed or bare.
func parseDefDest(b []byte, i int) (string, int, bool) {
	if i < len(b) && b[i] == '<' {
		j := i + 1
		for j < len(b) && b[j] != '>' && b[j] != '\n' {
			if b[j] == '\\' && j+1 < len(b) {
				j++
			}
			j++
		}
		if j >= len(b) || b[j] != '>' {
			return "", 0, false
		}
		return unescapeInline(b[i+1 : j]), j + 1, true
	}
	j := i
	for j < len(b) && b[j] > ' ' {
		if b[j] == '\\' && j+1 < len(b) {
			j++
		}
		j++
	}
	if j == i {
		return "", 0, false
	}
	return unescapeInline(b[i:j]), j, true
}

// parseDefTitle reads a quoted or parenthesised definition title.
func parseDefTitle(b []byte, i int) (string, int, bool) {
	if i >= len(b) {
		return "", 0, false
	}
	var closer byte
	switch b[i] {
	case '"':
		closer = '"'
	case '\'':
		closer = '\''
	case '(':
		closer = ')'
	default:
		return "", 0, false
	}
	j := i + 1
	for j < len(b) && b[j] != closer {
		if b[j] == '\\' && j+1 < len(b) {
			j++
		}
		j++
	}
	if j >= len(b) {
		return "", 0, false
	}
	return unescapeInline(b[i+1 : j]), j + 1, true
}

// --- deferred sections -----------------------------------------------------

// emitFootnotes emits every retained first definition, referenced or not, in
// definition order (spec §9.7, §10).
func (p *parser) emitFootnotes() error {
	if len(p.notes) == 0 {
		return nil
	}
	if err := p.h.enterBlock(blockFootnoteSection, nil); err != nil {
		return err
	}
	for _, d := range p.notes {
		if err := p.h.enterBlock(blockFootnoteDef, &blockDetail{Label: d.label}); err != nil {
			return err
		}
		if err := p.inlineAll([]byte(d.body)); err != nil {
			return err
		}
		if err := p.h.leaveBlock(blockFootnoteDef); err != nil {
			return err
		}
	}
	return p.h.leaveBlock(blockFootnoteSection)
}

// emitReferences emits the retained link definitions in source-like form. The
// renderer accumulates each line so that only the destination becomes
// clickable (spec §12.9).
func (p *parser) emitReferences() error {
	if len(p.links) == 0 {
		return nil
	}
	if err := p.h.enterBlock(blockRefSection, nil); err != nil {
		return err
	}
	for _, d := range p.links {
		// A destination holding whitespace keeps its angle brackets, which is
		// both its source form and what makes the rendered line unambiguous.
		dest := d.dest
		if dest == "" || strings.ContainsAny(dest, " \t") {
			dest = "<" + dest + ">"
		}
		line := "[" + d.label + "]: " + dest
		if d.title != "" {
			line += " \"" + d.title + "\""
		}
		if err := p.h.text(textNormal, []byte(line+"\n")); err != nil {
			return err
		}
	}
	return p.h.leaveBlock(blockRefSection)
}

// scanFootnoteRef recognises a footnote reference and returns its length and
// raw label. The span is self-contained: the label is detail, not text
// (spec §7.2, §9.7).
func scanFootnoteRef(b []byte) (int, string, bool) {
	if len(b) < 4 || b[1] != '^' {
		return 0, "", false
	}
	limit := len(b)
	if limit > maxDestLen {
		limit = maxDestLen
	}
	for i := 2; i < limit; i++ {
		switch b[i] {
		case ']':
			if i == 2 {
				return 0, "", false
			}
			return i + 1, string(b[2:i]), true
		case '[', ' ', '\t', '\n':
			return 0, "", false
		}
	}
	return 0, "", false
}
