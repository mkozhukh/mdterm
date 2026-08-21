package mdterm

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Inline analysis (spec §9).
//
// A window of paragraph text — or the whole content of a one-shot leaf such as
// a heading — is resolved into a list of nodes: typed text and nested spans.
// The block layer emits the nodes it is allowed to commit and keeps the rest.
//
// The parser runs over the window as a whole every time the window grows, so a
// construct that spans a line ending resolves as soon as its closer arrives. In
// streaming mode (final == false) it also reports the earliest offset that a
// later line could still reinterpret; the block layer never commits past it.

// inode is one resolved inline item. Spans carry their children; text nodes
// carry a payload that may alias the source window.
type inode struct {
	isSpan bool
	span   spanKind
	tkind  textKind
	text   []byte
	detail spanDetail
	kids   []inode

	start int // source offset; items are contiguous, so the next start is this end

	prev, next int // linked-list links, meaningless once collected
}

// delim is one unresolved emphasis-family delimiter run. start and end bound
// the part of the run that is still literal.
type delim struct {
	item     int
	ch       byte
	start    int
	end      int
	origLen  int
	canOpen  bool
	canClose bool
	dead     bool
}

func (d *delim) length() int { return d.end - d.start }

// bracket is one open link or image opener.
type bracket struct {
	item        int
	pos         int // offset of '[' or of '!' in "!["
	contentAt   int // offset just past the marker
	image       bool
	active      bool
	delimBottom int
}

type inlineParser struct {
	src   []byte
	prev  rune // character preceding the window, 0 at the start of a block
	final bool

	items      []inode
	head, tail int

	delims   []delim
	brackets []bracket

	pending int // earliest offset a later line may still reinterpret
	out     []inode
}

func (ip *inlineParser) reset(src []byte, prev rune, final bool) {
	ip.src, ip.prev, ip.final = src, prev, final
	ip.items = ip.items[:0]
	ip.head, ip.tail = -1, -1
	ip.delims = ip.delims[:0]
	ip.brackets = ip.brackets[:0]
	ip.pending = len(src)
	ip.out = ip.out[:0]
}

// run resolves the whole window.
func (ip *inlineParser) run() {
	ip.scan()
	ip.processEmphasis(0)
	if ip.final {
		return
	}
	// Anything that could still open a construct pins the frontier (spec §8.3).
	for i := range ip.delims {
		d := &ip.delims[i]
		if !d.dead && d.canOpen && d.length() > 0 {
			ip.mark(d.start)
		}
	}
	for _, b := range ip.brackets {
		ip.mark(b.pos)
	}
}

func (ip *inlineParser) mark(pos int) {
	if pos < ip.pending {
		ip.pending = pos
	}
}

// collect walks the resolved list in source order.
func (ip *inlineParser) collect() []inode {
	ip.out = ip.out[:0]
	for k := ip.head; k >= 0; k = ip.items[k].next {
		ip.out = append(ip.out, ip.items[k])
	}
	return ip.out
}

// commit returns the prefix of the window that no later line can change, and
// the byte offset just past it. The last line is always held back, so a Setext
// underline or a construct continued on the next line still applies (spec §8.3).
func (ip *inlineParser) commit() ([]inode, int) {
	limit := bytes.LastIndexByte(ip.src, '\n')
	if limit < 0 {
		return nil, 0
	}
	if ip.pending < limit {
		limit = ip.pending
	}
	nodes := ip.collect()
	end, n := 0, 0
	for i := range nodes {
		stop := len(ip.src)
		if i+1 < len(nodes) {
			stop = nodes[i+1].start
		}
		if stop > limit {
			break
		}
		end, n = stop, i+1
	}
	return nodes[:n], end
}

// --- linked list -----------------------------------------------------------

func (ip *inlineParser) push(n inode) int {
	n.prev, n.next = ip.tail, -1
	ip.items = append(ip.items, n)
	i := len(ip.items) - 1
	if ip.tail >= 0 {
		ip.items[ip.tail].next = i
	} else {
		ip.head = i
	}
	ip.tail = i
	return i
}

func (ip *inlineParser) pushText(k textKind, text []byte, start int) int {
	return ip.push(inode{tkind: k, text: text, start: start})
}

func (ip *inlineParser) unlink(i int) {
	n := &ip.items[i]
	if n.prev >= 0 {
		ip.items[n.prev].next = n.next
	} else {
		ip.head = n.next
	}
	if n.next >= 0 {
		ip.items[n.next].prev = n.prev
	} else {
		ip.tail = n.prev
	}
}

// wrap moves the items strictly between oi and ci into a new span node placed
// between them. The extracted items are already fully resolved.
func (ip *inlineParser) wrap(oi, ci int, k spanKind, d spanDetail, start int) int {
	var kids []inode
	for j := ip.items[oi].next; j != ci && j >= 0; j = ip.items[j].next {
		kids = append(kids, ip.items[j])
	}
	ip.items = append(ip.items, inode{isSpan: true, span: k, detail: d, kids: kids, start: start, prev: oi, next: ci})
	n := len(ip.items) - 1
	ip.items[oi].next = n
	ip.items[ci].prev = n
	return n
}

// truncate drops everything after item i, returning the removed items in order.
func (ip *inlineParser) truncate(i int) []inode {
	var kids []inode
	for j := ip.items[i].next; j >= 0; j = ip.items[j].next {
		kids = append(kids, ip.items[j])
	}
	ip.items[i].next = -1
	ip.tail = i
	return kids
}

// --- scanning --------------------------------------------------------------

// scan walks the window once, resolving the constructs that take precedence
// over emphasis and stacking the delimiters that do not (spec §9.1).
func (ip *inlineParser) scan() {
	src := ip.src
	i, textStart := 0, 0
	flush := func(end int) {
		if end > textStart {
			ip.pushText(textNormal, src[textStart:end], textStart)
		}
	}
	for i < len(src) {
		switch c := src[i]; c {
		case '\n':
			// Trailing spaces before the ending decide the break kind (spec §9.2).
			j := i
			for j > textStart && (src[j-1] == ' ' || src[j-1] == '\t') {
				j--
			}
			flush(j)
			k := textSoftBreak
			if i-j >= 2 {
				k = textHardBreak
			}
			ip.pushText(k, nil, j)
			i++
			textStart = i

		case 0:
			flush(i)
			ip.pushText(textNull, nil, i)
			i++
			textStart = i

		case '\\':
			if i+1 < len(src) && src[i+1] == '\n' {
				flush(i)
				ip.pushText(textHardBreak, nil, i)
				i += 2
				textStart = i
				continue
			}
			if i+1 < len(src) && isEscapable(src[i+1]) {
				flush(i)
				ip.pushText(textNormal, src[i+1:i+2], i)
				i += 2
				textStart = i
				continue
			}
			i++

		case '`':
			n := 1
			for i+n < len(src) && src[i+n] == '`' {
				n++
			}
			k := matchBacktickRun(src, i+n, n)
			if k < 0 {
				// A later line in the same paragraph may still close it, so the
				// run becomes its own node and pins the frontier (spec §9.4).
				flush(i)
				ip.pushText(textNormal, src[i:i+n], i)
				ip.mark(i)
				i += n
				textStart = i
				continue
			}
			flush(i)
			content := codeSpanContent(src[i+n : k])
			var kids []inode
			if len(content) > 0 {
				kids = []inode{{tkind: textCode, text: content, start: i + n}}
			}
			ip.push(inode{isSpan: true, span: spanCode, kids: kids, start: i})
			i = k + n
			textStart = i

		case '&':
			if n, ok := scanEntity(src[i:]); ok {
				flush(i)
				ip.pushText(textEntity, src[i:i+n], i)
				i += n
				textStart = i
				continue
			}
			i++

		case '<':
			if n, dest, ok := scanAngleAutolink(src[i:]); ok {
				flush(i)
				label := src[i+1 : i+n-1]
				ip.push(inode{
					isSpan: true, span: spanLink, start: i,
					detail: spanDetail{Dest: dest, Autolink: true},
					kids:   []inode{{tkind: textNormal, text: label, start: i + 1}},
				})
				i += n
				textStart = i
				continue
			}
			if n, ok := scanInlineHTML(src[i:]); ok {
				flush(i)
				ip.pushText(textHTML, src[i:i+n], i)
				i += n
				textStart = i
				continue
			}
			if !ip.final && looksLikeHTMLStart(src[i:]) {
				// A later line may still complete an autolink or an HTML
				// construct (spec §9.9), so the marker becomes its own node
				// and pins the frontier.
				flush(i)
				ip.pushText(textNormal, src[i:i+1], i)
				ip.mark(i)
				i++
				textStart = i
				continue
			}
			i++

		case '[':
			if n, label, ok := scanFootnoteRef(src[i:]); ok {
				// A footnote reference is self-contained: enter and leave are
				// adjacent and the label is detail (spec §7.2, §9.7).
				flush(i)
				ip.push(inode{
					isSpan: true, span: spanFootnoteRef, start: i,
					detail: spanDetail{Label: label},
				})
				i += n
				textStart = i
				continue
			}
			flush(i)
			item := ip.pushText(textNormal, src[i:i+1], i)
			ip.brackets = append(ip.brackets, bracket{
				item: item, pos: i, contentAt: i + 1, active: true, delimBottom: len(ip.delims),
			})
			i++
			textStart = i

		case '!':
			if i+1 < len(src) && src[i+1] == '[' {
				flush(i)
				item := ip.pushText(textNormal, src[i:i+2], i)
				ip.brackets = append(ip.brackets, bracket{
					item: item, pos: i, contentAt: i + 2, image: true, active: true, delimBottom: len(ip.delims),
				})
				i += 2
				textStart = i
				continue
			}
			i++

		case ']':
			if len(ip.brackets) == 0 {
				i++
				continue
			}
			b := ip.brackets[len(ip.brackets)-1]
			ip.brackets = ip.brackets[:len(ip.brackets)-1]
			if !b.active {
				i++
				continue
			}
			flush(i)
			end, det, kind, ok := ip.linkTail(i+1, b, i)
			if !ok {
				ip.pushText(textNormal, src[i:i+1], i)
				i++
				textStart = i
				continue
			}
			ip.closeBracket(b, kind, det)
			i = end
			textStart = i

		case '*', '_', '~', '=':
			n := 1
			for i+n < len(src) && src[i+n] == c {
				n++
			}
			if !runLengthAllowed(c, n) {
				i += n
				continue
			}
			canOpen, canClose := delimFlags(c, ip.runeBefore(i), ip.runeAfter(i+n))
			if !canOpen && !canClose {
				i += n
				continue
			}
			flush(i)
			item := ip.pushText(textNormal, src[i:i+n], i)
			ip.delims = append(ip.delims, delim{
				item: item, ch: c, start: i, end: i + n, origLen: n,
				canOpen: canOpen, canClose: canClose,
			})
			i += n
			textStart = i

		default:
			if ip.atWordStart(i) {
				if n, dest, ok := scanPermissiveAutolink(src, i); ok {
					flush(i)
					ip.push(inode{
						isSpan: true, span: spanLink, start: i,
						detail: spanDetail{Dest: dest, Autolink: true},
						kids:   []inode{{tkind: textNormal, text: src[i : i+n], start: i}},
					})
					i += n
					textStart = i
					continue
				}
			}
			i++
		}
	}
	flush(len(src))
}

// closeBracket turns the open bracket and everything after it into one span.
func (ip *inlineParser) closeBracket(b bracket, k spanKind, d spanDetail) {
	ip.processEmphasis(b.delimBottom)
	kids := ip.truncate(b.item)
	prev := ip.items[b.item].prev
	ip.unlink(b.item)
	ip.tail = prev
	ip.delims = ip.delims[:b.delimBottom]
	ip.push(inode{isSpan: true, span: k, detail: d, kids: kids, start: b.pos})
	// A link may not contain another link (CommonMark); images may.
	if k == spanLink || k == spanRefLink {
		for j := range ip.brackets {
			if !ip.brackets[j].image {
				ip.brackets[j].active = false
			}
		}
	}
}

// linkTail resolves what follows a closing bracket: an inline destination, a
// reference label, or a shortcut reference (spec §9.5, §9.6).
func (ip *inlineParser) linkTail(at int, b bracket, closeAt int) (end int, d spanDetail, k spanKind, ok bool) {
	src := ip.src
	if at < len(src) && src[at] == '(' {
		if dest, title, e, ok := parseInlineDest(src, at); ok {
			return e, spanDetail{Dest: dest, Title: title}, pick(b.image, spanImage, spanLink), true
		}
	}
	label := ""
	end = closeAt + 1
	if at < len(src) && src[at] == '[' {
		e, full, ok := parseLabel(src, at)
		if !ok {
			return 0, d, k, false
		}
		label, end = full, e
	}
	if strings.TrimSpace(label) == "" {
		label = string(src[b.contentAt:closeAt])
	}
	if strings.TrimSpace(label) == "" {
		return 0, d, k, false
	}
	return end, spanDetail{Label: label}, pick(b.image, spanRefImage, spanRefLink), true
}

func pick(cond bool, yes, no spanKind) spanKind {
	if cond {
		return yes
	}
	return no
}

// runeBefore reports the character preceding offset i, used by the flanking
// rules. Offset zero falls back to the context the block layer supplied.
func (ip *inlineParser) runeBefore(i int) rune {
	if i == 0 {
		return ip.prev
	}
	r, _ := utf8.DecodeLastRune(ip.src[:i])
	return r
}

func (ip *inlineParser) runeAfter(i int) rune {
	if i >= len(ip.src) {
		return 0
	}
	r, _ := utf8.DecodeRune(ip.src[i:])
	return r
}

// atWordStart reports whether offset i may begin a permissive autolink.
func (ip *inlineParser) atWordStart(i int) bool {
	r := ip.runeBefore(i)
	if r == 0 {
		return true
	}
	if r < utf8.RuneSelf {
		return !isURLBoundaryByte(byte(r))
	}
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// --- emphasis --------------------------------------------------------------

func delimIndex(c byte) int {
	switch c {
	case '*':
		return 0
	case '_':
		return 1
	case '~':
		return 2
	default:
		return 3
	}
}

// runLengthAllowed rejects runs that cannot pair in this profile: strikethrough
// takes one or two tildes, highlight takes exactly two equals signs (spec §9.3,
// §9.10).
func runLengthAllowed(c byte, n int) bool {
	switch c {
	case '~':
		return n <= 2
	case '=':
		return n == 2
	default:
		return true
	}
}

// delimFlags applies the CommonMark flanking rules.
func delimFlags(c byte, before, after rune) (canOpen, canClose bool) {
	bw, bp := isInlineSpace(before), isInlinePunct(before)
	aw, ap := isInlineSpace(after), isInlinePunct(after)
	left := !aw && (!ap || bw || bp)
	right := !bw && (!bp || aw || ap)
	if c == '_' {
		return left && (!right || bp), right && (!left || ap)
	}
	return left, right
}

// processEmphasis pairs delimiters at or above bottom, innermost first, exactly
// as the CommonMark algorithm prescribes (spec §9.3).
func (ip *inlineParser) processEmphasis(bottom int) {
	var openersBottom [4][3]int
	for a := range openersBottom {
		for b := range openersBottom[a] {
			openersBottom[a][b] = bottom
		}
	}
	for ci := bottom; ci < len(ip.delims); ci++ {
		closer := &ip.delims[ci]
		if closer.dead || !closer.canClose || closer.length() == 0 {
			continue
		}
		ch := closer.ch
		slot := &openersBottom[delimIndex(ch)][closer.length()%3]
		oi := -1
		for k := ci - 1; k >= *slot && k >= bottom; k-- {
			o := &ip.delims[k]
			if o.dead || o.ch != ch || !o.canOpen || o.length() == 0 {
				continue
			}
			if ch == '*' || ch == '_' {
				// Rule of three.
				if (o.canClose || closer.canOpen) &&
					(o.origLen+closer.origLen)%3 == 0 &&
					!(o.origLen%3 == 0 && closer.origLen%3 == 0) {
					continue
				}
			} else if o.length() != closer.length() {
				// Strikethrough and highlight require matching run lengths.
				continue
			}
			oi = k
			break
		}
		if oi < 0 {
			*slot = ci
			if !closer.canOpen {
				closer.dead = true
			}
			continue
		}
		opener := &ip.delims[oi]
		n := 1
		kind := spanEmphasis
		switch ch {
		case '~':
			n, kind = opener.length(), spanStrike
		case '=':
			n, kind = opener.length(), spanHighlight
		default:
			if opener.length() >= 2 && closer.length() >= 2 {
				n, kind = 2, spanStrong
			}
		}
		for k := oi + 1; k < ci; k++ {
			ip.delims[k].dead = true
		}
		opener.end -= n
		start := opener.end
		closer.start += n
		ip.wrap(opener.item, closer.item, kind, spanDetail{}, start)
		if opener.length() == 0 {
			ip.unlink(opener.item)
			opener.dead = true
		} else {
			ip.items[opener.item].text = ip.src[opener.start:opener.end]
		}
		if closer.length() == 0 {
			ip.unlink(closer.item)
			closer.dead = true
		} else {
			ip.items[closer.item].text = ip.src[closer.start:closer.end]
			ip.items[closer.item].start = closer.start
			ci-- // the same closer may still pair with an earlier opener
		}
	}
}

// --- character classes -----------------------------------------------------

func isInlineSpace(r rune) bool {
	return r == 0 || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f' || unicode.IsSpace(r)
}

func isInlinePunct(r rune) bool {
	if r == 0 {
		return false
	}
	if r < utf8.RuneSelf {
		return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", byte(r)) >= 0
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func isEscapable(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// --- code spans ------------------------------------------------------------

// matchBacktickRun finds the next run of exactly n backticks at or after from.
func matchBacktickRun(src []byte, from, n int) int {
	for i := from; i < len(src); {
		if src[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(src) && src[j] == '`' {
			j++
		}
		if j-i == n {
			return i
		}
		i = j
	}
	return -1
}

// codeSpanContent applies the CommonMark code-span normalisation: line endings
// become single spaces, and one space is stripped from each end when the
// content is padded on both sides (spec §9.4).
func codeSpanContent(b []byte) []byte {
	out := make([]byte, len(b))
	copy(out, b)
	blank := true
	for i, c := range out {
		if c == '\n' {
			out[i] = ' '
		}
		if out[i] != ' ' {
			blank = false
		}
	}
	if len(out) >= 2 && out[0] == ' ' && out[len(out)-1] == ' ' && !blank {
		out = out[1 : len(out)-1]
	}
	return out
}
