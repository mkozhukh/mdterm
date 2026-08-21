package mdterm

import (
	"bytes"
	"strings"
)

// HTML block and inline HTML syntax (spec §8.9, §9.9).
//
// Markdown inside an HTML block is not parsed; its lines are handed to the
// renderer verbatim. Recognition of the construct boundaries is the parser's
// only job here — interpreting tags is the renderer's (spec §12.8).

// htmlKind is one of the seven CommonMark HTML block start conditions. Each
// kind carries its own end condition.
type htmlKind uint8

const (
	htmlNone htmlKind = iota
	htmlRaw           // <script, <pre, <style, <textarea
	htmlComment
	htmlPI
	htmlDecl
	htmlCDATA
	htmlKnownTag // a block-level tag name
	htmlAnyTag   // a complete tag alone on its line
)

// rawBlockTags are the type-one starts, whose content is verbatim until the
// matching closing tag appears.
var rawBlockTags = []string{"script", "pre", "style", "textarea"}

// blockTagNames are the type-six starts, which run to the next blank line.
var blockTagNames = map[string]bool{
	"address": true, "article": true, "aside": true, "base": true,
	"basefont": true, "blockquote": true, "body": true, "caption": true,
	"center": true, "col": true, "colgroup": true, "dd": true, "details": true,
	"dialog": true, "dir": true, "div": true, "dl": true, "dt": true,
	"fieldset": true, "figcaption": true, "figure": true, "footer": true,
	"form": true, "frame": true, "frameset": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "head": true,
	"header": true, "hr": true, "html": true, "iframe": true, "legend": true,
	"li": true, "link": true, "main": true, "menu": true, "menuitem": true,
	"nav": true, "noframes": true, "ol": true, "optgroup": true,
	"option": true, "p": true, "param": true, "search": true, "section": true,
	"summary": true, "table": true, "tbody": true, "td": true, "tfoot": true,
	"th": true, "thead": true, "title": true, "tr": true, "track": true,
	"ul": true,
}

// scanHTMLBlockStart classifies a line as the opener of an HTML block. Only the
// last condition is barred from interrupting a paragraph (CommonMark).
func scanHTMLBlockStart(li lineInfo, inParagraph bool) (htmlKind, bool) {
	if li.blank || li.indent >= 4 {
		return htmlNone, false
	}
	b := li.rest()
	if b[0] != '<' {
		return htmlNone, false
	}
	switch {
	case hasPrefixFold(b, "<!--"):
		return htmlComment, true
	case hasPrefixFold(b, "<?"):
		return htmlPI, true
	case bytes.HasPrefix(b, []byte("<![CDATA[")):
		return htmlCDATA, true
	case len(b) > 2 && b[1] == '!' && isASCIILetter(b[2]):
		return htmlDecl, true
	}

	name, after, closing := htmlTagName(b)
	if name == "" {
		return htmlNone, false
	}
	for _, tag := range rawBlockTags {
		if name == tag && !closing && isTagNameEnd(after, true) {
			return htmlRaw, true
		}
	}
	if blockTagNames[name] && isTagNameEnd(after, false) {
		return htmlKnownTag, true
	}
	if inParagraph {
		return htmlNone, false
	}
	// A complete tag with nothing but whitespace after it.
	if _, n, ok := parseHTMLTag(b); ok && len(bytes.TrimRight(b[n:], " \t")) == 0 {
		return htmlAnyTag, true
	}
	return htmlNone, false
}

// htmlTagName reads the tag name at the start of a construct.
func htmlTagName(b []byte) (name string, after []byte, closing bool) {
	i := 1
	if i < len(b) && b[i] == '/' {
		closing, i = true, i+1
	}
	start := i
	for i < len(b) && (isASCIILetter(b[i]) || isASCIIDigit(b[i]) || b[i] == '-') {
		i++
	}
	if i == start || !isASCIILetter(b[start]) {
		return "", nil, closing
	}
	return strings.ToLower(string(b[start:i])), b[i:], closing
}

// isTagNameEnd reports whether what follows a tag name may end it. Type-one
// starts do not accept a self-closing slash.
func isTagNameEnd(after []byte, raw bool) bool {
	if len(after) == 0 {
		return true
	}
	switch after[0] {
	case ' ', '\t', '>':
		return true
	case '/':
		return !raw && len(after) > 1 && after[1] == '>'
	}
	return false
}

// htmlBlockEnds reports whether a line satisfies the end condition of an open
// HTML block. Types with an in-line terminator include the closing line;
// blank-terminated types do not.
func htmlBlockEnds(li lineInfo, k htmlKind) (ends, includeLine bool) {
	b := li.raw
	switch k {
	case htmlRaw:
		for _, tag := range rawBlockTags {
			if indexFold(b, "</"+tag+">") >= 0 {
				return true, true
			}
		}
		return false, false
	case htmlComment:
		return bytes.Contains(b, []byte("-->")), true
	case htmlPI:
		return bytes.Contains(b, []byte("?>")), true
	case htmlDecl:
		return bytes.IndexByte(b, '>') >= 0, true
	case htmlCDATA:
		return bytes.Contains(b, []byte("]]>")), true
	}
	return li.blank, false
}

// indexFold finds a case-insensitive ASCII substring.
func indexFold(b []byte, s string) int {
	for i := 0; i+len(s) <= len(b); i++ {
		if hasPrefixFold(b[i:], s) {
			return i
		}
	}
	return -1
}

// --- tags ------------------------------------------------------------------

// htmlAttr is one parsed attribute with its entity-decoded value.
type htmlAttr struct {
	name  string
	value string
}

// htmlTag is a parsed open or closing tag.
type htmlTag struct {
	name    string // lowercase
	closing bool
	attrs   []htmlAttr
}

// attr returns an attribute value, matched case-insensitively.
func (t *htmlTag) attr(name string) (string, bool) {
	for _, a := range t.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

// parseHTMLTag parses a complete open or closing tag starting at b[0] == '<'
// and returns its length. It fails if the tag is malformed or unterminated.
func parseHTMLTag(b []byte) (t htmlTag, n int, ok bool) {
	name, after, closing := htmlTagName(b)
	if name == "" {
		return t, 0, false
	}
	t.name, t.closing = name, closing
	i := len(b) - len(after)
	if closing {
		for i < len(b) && isHTMLSpace(b[i]) {
			i++
		}
		if i < len(b) && b[i] == '>' {
			return t, i + 1, true
		}
		return t, 0, false
	}
	for i < len(b) {
		switch {
		case isHTMLSpace(b[i]):
			i++
		case b[i] == '>':
			return t, i + 1, true
		case b[i] == '/':
			if i+1 < len(b) && b[i+1] == '>' {
				return t, i + 2, true
			}
			return t, 0, false
		default:
			a, next, ok := parseHTMLAttr(b, i)
			if !ok {
				return t, 0, false
			}
			if len(t.attrs) < maxHTMLAttrs {
				t.attrs = append(t.attrs, a)
			}
			i = next
		}
	}
	return t, 0, false
}

// maxHTMLAttrs caps stored attributes defensively (spec §18.2).
const maxHTMLAttrs = 32

func parseHTMLAttr(b []byte, i int) (a htmlAttr, next int, ok bool) {
	start := i
	for i < len(b) && (isASCIILetter(b[i]) || isASCIIDigit(b[i]) ||
		b[i] == '_' || b[i] == '-' || b[i] == ':' || b[i] == '.') {
		i++
	}
	if i == start {
		return a, 0, false
	}
	a.name = strings.ToLower(string(b[start:i]))
	j := i
	for j < len(b) && isHTMLSpace(b[j]) {
		j++
	}
	if j >= len(b) || b[j] != '=' {
		return a, i, true // a valueless attribute
	}
	j++
	for j < len(b) && isHTMLSpace(b[j]) {
		j++
	}
	if j >= len(b) {
		return a, 0, false
	}
	switch q := b[j]; q {
	case '"', '\'':
		end := bytes.IndexByte(b[j+1:], q)
		if end < 0 {
			return a, 0, false
		}
		a.value = decodeHTMLText(b[j+1 : j+1+end])
		return a, j + end + 2, true
	default:
		k := j
		for k < len(b) && !isHTMLSpace(b[k]) && b[k] != '>' && b[k] != '"' &&
			b[k] != '\'' && b[k] != '=' && b[k] != '<' && b[k] != '`' {
			k++
		}
		if k == j {
			return a, 0, false
		}
		a.value = decodeHTMLText(b[j:k])
		return a, k, true
	}
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// decodeHTMLText decodes the known character references in attribute values
// and HTML text (spec §12.8).
func decodeHTMLText(b []byte) string {
	if bytes.IndexByte(b, '&') < 0 {
		return string(b)
	}
	var sb strings.Builder
	for i := 0; i < len(b); {
		if b[i] == '&' {
			if n, ok := scanEntity(b[i:]); ok {
				if s, ok := decodeEntity(b[i : i+n]); ok {
					sb.WriteString(s)
					i += n
					continue
				}
			}
		}
		sb.WriteByte(b[i])
		i++
	}
	return sb.String()
}

// --- inline HTML -----------------------------------------------------------

// scanInlineHTML recognises an HTML construct at the start of b and returns its
// length (spec §9.9).
func scanInlineHTML(b []byte) (int, bool) {
	switch {
	case hasPrefixFold(b, "<!--"):
		if i := bytes.Index(b[4:], []byte("-->")); i >= 0 {
			return i + 7, true
		}
		return 0, false
	case hasPrefixFold(b, "<?"):
		if i := bytes.Index(b[2:], []byte("?>")); i >= 0 {
			return i + 4, true
		}
		return 0, false
	case bytes.HasPrefix(b, []byte("<![CDATA[")):
		if i := bytes.Index(b[9:], []byte("]]>")); i >= 0 {
			return i + 12, true
		}
		return 0, false
	case len(b) > 2 && b[1] == '!' && isASCIILetter(b[2]):
		if i := bytes.IndexByte(b, '>'); i >= 0 {
			return i + 1, true
		}
		return 0, false
	}
	if _, n, ok := parseHTMLTag(b); ok {
		return n, true
	}
	return 0, false
}

// looksLikeHTMLStart reports whether a '<' may still become an HTML construct
// once more of the paragraph arrives, which pins the commit frontier (§8.3).
func looksLikeHTMLStart(b []byte) bool {
	if len(b) < 2 {
		return true
	}
	switch c := b[1]; {
	case c == '!' || c == '?' || c == '/':
		return true
	default:
		return isASCIILetter(c)
	}
}
