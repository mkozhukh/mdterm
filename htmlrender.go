package mdterm

import "bytes"

// Terminal presentation of raw HTML (spec §12.8, §13.7).
//
// Both HTML blocks and inline HTML arrive as HTML text events, so one scanner
// serves both. Its construct state survives callback boundaries, which is what
// keeps a comment terminator split across writes from leaking the comment
// (spec §8.9, §6.2).

// htmlMode is the construct the scanner is currently inside.
type htmlMode uint8

const (
	htmlModeText htmlMode = iota
	htmlModeComment
	htmlModeCDATA
	htmlModePI
	htmlModeDecl
)

// maxHTMLHold bounds the unterminated construct held across callbacks. Past it
// the held bytes are shown verbatim rather than accumulated (spec §18.2).
const maxHTMLHold = 8192

// htmlText feeds raw HTML bytes to the scanner.
func (r *renderer) htmlText(b []byte) error {
	r.hbuf = append(r.hbuf, b...)
	return r.htmlConsume(false)
}

// htmlFinish flushes a partial construct when its block, or the document,
// ends (spec §10, step 9).
func (r *renderer) htmlFinish() error {
	if len(r.hbuf) == 0 && r.hmode == htmlModeText {
		return nil
	}
	err := r.htmlConsume(true)
	r.hbuf, r.hmode, r.hHid = r.hbuf[:0], htmlModeText, false
	return err
}

func (r *renderer) htmlConsume(final bool) error {
	i, wait := 0, false
	var err error
	for i < len(r.hbuf) && !wait {
		// A construct that outgrows the hold budget is resolved as if input
		// had ended, so the buffer cannot grow without bound.
		flush := final || len(r.hbuf)-i > maxHTMLHold
		switch r.hmode {
		case htmlModeComment:
			// A comment is hidden completely (spec §12.8).
			i, wait = r.htmlSkipTo(i, "-->", flush)
		case htmlModeCDATA:
			// The markers go, the content stays (spec §12.8).
			i, wait, err = r.htmlCopyTo(i, "]]>", false, flush)
		case htmlModePI:
			i, wait, err = r.htmlCopyTo(i, "?>", true, flush)
		case htmlModeDecl:
			i, wait, err = r.htmlCopyTo(i, ">", true, flush)
		default:
			i, wait, err = r.htmlPlain(i, flush)
		}
		if err != nil {
			return err
		}
	}
	r.hbuf = r.hbuf[:copy(r.hbuf, r.hbuf[i:])]
	return nil
}

// htmlSkipTo discards bytes through a terminator without showing them. While
// the terminator has not arrived it keeps back the bytes that could still be
// its beginning.
func (r *renderer) htmlSkipTo(i int, term string, final bool) (int, bool) {
	if j := bytes.Index(r.hbuf[i:], []byte(term)); j >= 0 {
		r.hmode, r.hHid = htmlModeText, true
		return i + j + len(term), false
	}
	if final {
		r.hmode, r.hHid = htmlModeText, true
		return len(r.hbuf), false
	}
	if keep := len(r.hbuf) - len(term) + 1; keep > i {
		i = keep
	}
	return i, true
}

// htmlCopyTo shows bytes through a terminator, with or without the terminator
// itself, holding back only what a split terminator could need.
func (r *renderer) htmlCopyTo(i int, term string, keepTerm, final bool) (int, bool, error) {
	if j := bytes.Index(r.hbuf[i:], []byte(term)); j >= 0 {
		end := i + j
		if keepTerm {
			end += len(term)
		}
		if err := r.htmlShow(r.hbuf[i:end]); err != nil {
			return i, false, err
		}
		r.hmode = htmlModeText
		return i + j + len(term), false, nil
	}
	end := len(r.hbuf)
	if !final {
		if end -= len(term) - 1; end < i {
			end = i
		}
	}
	if err := r.htmlShow(r.hbuf[i:end]); err != nil {
		return i, false, err
	}
	if final {
		r.hmode = htmlModeText
		return len(r.hbuf), false, nil
	}
	return end, true, nil
}

// htmlPlain handles literal text and the start of the next construct.
func (r *renderer) htmlPlain(i int, final bool) (int, bool, error) {
	b := r.hbuf
	j := bytes.IndexByte(b[i:], '<')
	if j != 0 {
		end := len(b)
		if j > 0 {
			end = i + j
		}
		if err := r.htmlShow(b[i:end]); err != nil {
			return i, false, err
		}
		if j < 0 {
			return len(b), false, nil
		}
		i = end
	}

	rest := b[i:]
	switch {
	case hasPrefixFold(rest, "<!--"):
		r.hmode = htmlModeComment
		return i + 4, false, nil
	case bytes.HasPrefix(rest, []byte("<![CDATA[")):
		r.hmode = htmlModeCDATA
		return i + 9, false, nil
	case hasPrefixFold(rest, "<?"):
		r.hmode = htmlModePI
		if err := r.htmlShow(rest[:2]); err != nil {
			return i, false, err
		}
		return i + 2, false, nil
	case len(rest) > 2 && rest[1] == '!' && isASCIILetter(rest[2]):
		r.hmode = htmlModeDecl
		if err := r.htmlShow(rest[:2]); err != nil {
			return i, false, err
		}
		return i + 2, false, nil
	}
	if !final && htmlPrefixIncomplete(rest) {
		return i, true, nil
	}
	if t, n, ok := parseHTMLTag(rest); ok {
		if err := r.htmlTag(t, rest[:n]); err != nil {
			return i, false, err
		}
		return i + n, false, nil
	}
	if !final && looksLikeHTMLStart(rest) && bytes.IndexByte(rest, '>') < 0 {
		return i, true, nil
	}
	// Not a construct after all.
	if err := r.htmlShow(rest[:1]); err != nil {
		return i, false, err
	}
	return i + 1, false, nil
}

// htmlPrefixIncomplete reports whether the available bytes are still a proper
// prefix of a construct marker and so cannot yet be classified.
func htmlPrefixIncomplete(rest []byte) bool {
	if len(rest) == 1 {
		return true
	}
	if len(rest) == 2 && rest[1] == '!' {
		return true
	}
	for _, s := range []string{"<!--", "<![CDATA["} {
		if len(rest) < len(s) && s[:len(rest)] == string(rest) {
			return true
		}
	}
	return false
}

// htmlShow writes literal HTML text with its known entities decoded. A newline
// that would only repeat a line ending already produced — after a hidden
// comment or a break tag — is dropped.
func (r *renderer) htmlShow(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if r.hHid {
		if b[0] == '\n' && r.atLineStart {
			b = b[1:]
		}
		r.hHid = false
	}
	if len(b) == 0 {
		return nil
	}
	return r.writeText([]byte(decodeHTMLText(b)))
}

// writeText writes visible content one line at a time so that every line gets
// its container prefix (spec §12.4).
func (r *renderer) writeText(b []byte) error {
	for len(b) > 0 {
		seg := b
		if nl := bytes.IndexByte(b, '\n'); nl >= 0 {
			seg, b = b[:nl+1], b[nl+1:]
		} else {
			b = nil
		}
		if err := r.beginContent(); err != nil {
			return err
		}
		if err := r.write(seg); err != nil {
			return err
		}
	}
	return nil
}

// --- tags ------------------------------------------------------------------

// htmlStyleKey normalizes the tag names that share a terminal behaviour, so a
// span opened by one spelling can be closed by another.
func htmlStyleKey(name string) string {
	switch name {
	case "b", "strong":
		return "b"
	case "i", "em":
		return "i"
	case "s", "del", "strike":
		return "s"
	case "code", "kbd":
		return "code"
	}
	return name
}

// htmlTag applies the terminal behaviour of a recognized presentation tag.
// Everything else stays visible verbatim (spec §9.9, §13.7).
func (r *renderer) htmlTag(t htmlTag, raw []byte) error {
	switch t.name {
	case "b", "strong":
		return r.htmlEmphTag(t, raw, attrBold, r.theme.Bold)
	case "i", "em":
		return r.htmlEmphTag(t, raw, attrItalic, r.theme.Italic)
	case "s", "del", "strike":
		return r.htmlEmphTag(t, raw, attrStrike, r.theme.Strike)
	case "code", "kbd":
		return r.htmlIsoTag(t, raw, r.theme.Code)
	case "br":
		if t.closing {
			break
		}
		if err := r.beginContent(); err != nil {
			return err
		}
		if err := r.writeString("\n"); err != nil {
			return err
		}
		// The break supplied the line ending, so the source newline that may
		// follow it would only add an empty line. The next line re-arms its
		// container prefix by itself.
		r.hHid = true
		return nil
	case "a":
		return r.htmlAnchor(t, raw)
	case "img":
		if t.closing {
			break
		}
		return r.htmlImage(t)
	}
	return r.writeText(raw)
}

func (r *renderer) htmlEmphTag(t htmlTag, raw []byte, a emphAttr, st Style) error {
	if t.closing {
		if !r.htmlPop(t.name) {
			return r.writeText(raw)
		}
		return r.closeEmph(a, st)
	}
	if !r.htmlPush(t.name) {
		return r.writeText(raw)
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	return r.openEmph(a, st)
}

func (r *renderer) htmlIsoTag(t htmlTag, raw []byte, st Style) error {
	if t.closing {
		if !r.htmlPop(t.name) {
			return r.writeText(raw)
		}
		return r.closeIso()
	}
	if !r.htmlPush(t.name) {
		return r.writeText(raw)
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	return r.openIso(st)
}

// htmlAnchor behaves like a Markdown link, with its href decoded (spec §13.7).
func (r *renderer) htmlAnchor(t htmlTag, raw []byte) error {
	if t.closing {
		if !r.htmlPop(t.name) {
			return r.writeText(raw)
		}
		return r.closeLink()
	}
	if !r.htmlPush(t.name) {
		return r.writeText(raw)
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	href, _ := t.attr("href")
	return r.openLink(&spanDetail{Dest: href})
}

// htmlImage shows its alt text and uses its source for the link or the visible
// suffix. It adds no Markdown image label (spec §13.4).
func (r *renderer) htmlImage(t htmlTag) error {
	src, _ := t.attr("src")
	alt, _ := t.attr("alt")
	if alt == "" {
		alt = src
	}
	if alt == "" {
		return nil
	}
	if err := r.beginContent(); err != nil {
		return err
	}
	if r.links && src != "" {
		if err := r.writeStyle(osc8Open(src)); err != nil {
			return err
		}
	}
	if err := r.openIso(r.theme.Image); err != nil {
		return err
	}
	if err := r.writeString(alt); err != nil {
		return err
	}
	if err := r.closeIso(); err != nil {
		return err
	}
	if src == "" {
		return nil
	}
	if r.links {
		return r.writeStyle(osc8Close)
	}
	return r.annotate(" ", "("+src+")")
}

// htmlPush and htmlPop track the recognized tags that are open, so a closing
// tag with no opener stays verbatim instead of unbalancing the style stacks.
//
// A push refused by the depth cap reports false and its tag stays verbatim too:
// a style the stack cannot record has nothing to close it later, and would both
// leak past the document and leave its closing tag visible (spec §18.2).
func (r *renderer) htmlPush(name string) bool {
	if len(r.hstack) >= maxStyleDepth {
		return false
	}
	r.hstack = append(r.hstack, htmlStyleKey(name))
	return true
}

func (r *renderer) htmlPop(name string) bool {
	n := len(r.hstack)
	if n > 0 && r.hstack[n-1] == htmlStyleKey(name) {
		r.hstack = r.hstack[:n-1]
		return true
	}
	return false
}
