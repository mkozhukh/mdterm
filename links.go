package mdterm

import (
	"bytes"
	"strings"
)

// Link, image, and autolink syntax (spec §9.5).

// maxDestLen bounds a captured destination or title (spec §18.2). Truncation
// keeps the visible label intact and the generated sequences well formed.
const maxDestLen = 4096

// parseInlineDest parses "(dest)" or "(dest \"title\")" starting at the opening
// parenthesis and returns the offset just past the closing one.
func parseInlineDest(src []byte, at int) (dest, title string, end int, ok bool) {
	i := skipLinkSpace(src, at+1)
	var d []byte
	if i < len(src) && src[i] == '<' {
		j := i + 1
		for j < len(src) && src[j] != '>' && src[j] != '\n' {
			if src[j] == '\\' && j+1 < len(src) {
				j++
			}
			j++
		}
		if j >= len(src) || src[j] != '>' {
			return "", "", 0, false
		}
		d = src[i+1 : j]
		i = j + 1
	} else {
		depth := 0
		j := i
		for j < len(src) {
			c := src[j]
			if c == '\\' && j+1 < len(src) {
				j += 2
				continue
			}
			if c <= ' ' {
				break
			}
			if c == '(' {
				depth++
			} else if c == ')' {
				if depth == 0 {
					break
				}
				depth--
			}
			j++
		}
		d = src[i:j]
		i = j
	}
	i = skipLinkSpace(src, i)
	if i < len(src) && (src[i] == '"' || src[i] == '\'' || src[i] == '(') {
		closer := src[i]
		if closer == '(' {
			closer = ')'
		}
		j := i + 1
		for j < len(src) && src[j] != closer {
			if src[j] == '\\' && j+1 < len(src) {
				j++
			}
			j++
		}
		if j >= len(src) {
			return "", "", 0, false
		}
		title = unescapeInline(src[i+1 : j])
		i = skipLinkSpace(src, j+1)
	}
	if i >= len(src) || src[i] != ')' {
		return "", "", 0, false
	}
	return unescapeInline(d), title, i + 1, true
}

// skipLinkSpace skips the whitespace allowed inside a link destination, which
// may include a line ending.
func skipLinkSpace(src []byte, i int) int {
	for i < len(src) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\n') {
		i++
	}
	return i
}

// parseLabel reads a bracketed reference label and returns the offset past it.
func parseLabel(src []byte, at int) (end int, label string, ok bool) {
	for i := at + 1; i < len(src) && i-at <= maxDestLen; i++ {
		switch src[i] {
		case '\\':
			i++
		case '[':
			return 0, "", false
		case ']':
			return i + 1, string(src[at+1 : i]), true
		}
	}
	return 0, "", false
}

// unescapeInline removes backslash escapes from captured attribute text so the
// stored destination or title is the decoded form (spec §9.5).
func unescapeInline(b []byte) string {
	if len(b) > maxDestLen {
		b = b[:maxDestLen]
	}
	if bytes.IndexByte(b, '\\') < 0 {
		return string(b)
	}
	var sb strings.Builder
	for i := 0; i < len(b); i++ {
		if b[i] == '\\' && i+1 < len(b) && isEscapable(b[i+1]) {
			i++
		}
		sb.WriteByte(b[i])
	}
	return sb.String()
}

// scanAngleAutolink recognises <scheme:...> and <local@domain> and returns the
// length of the construct together with the destination.
func scanAngleAutolink(b []byte) (n int, dest string, ok bool) {
	end := bytes.IndexByte(b, '>')
	if end < 0 || end == 1 {
		return 0, "", false
	}
	body := b[1:end]
	for _, c := range body {
		if c <= ' ' || c == '<' {
			return 0, "", false
		}
	}
	if i := bytes.IndexByte(body, ':'); i > 0 && validScheme(body[:i]) {
		return end + 1, string(body), true
	}
	if isEmailBody(body) {
		return end + 1, "mailto:" + string(body), true
	}
	return 0, "", false
}

func validScheme(b []byte) bool {
	if len(b) < 2 || len(b) > 32 || !isASCIILetter(b[0]) {
		return false
	}
	for _, c := range b[1:] {
		if !isASCIILetter(c) && !isASCIIDigit(c) && c != '+' && c != '.' && c != '-' {
			return false
		}
	}
	return true
}

// scanPermissiveAutolink recognises a bare URL, www address, or email address
// at offset i, excluding boundary punctuation (spec §9.5).
func scanPermissiveAutolink(src []byte, i int) (n int, dest string, ok bool) {
	rest := src[i:]
	for _, scheme := range []string{"http://", "https://", "ftp://"} {
		if hasPrefixFold(rest, scheme) {
			n = urlExtent(rest)
			if n <= len(scheme) {
				return 0, "", false
			}
			return n, string(rest[:n]), true
		}
	}
	if hasPrefixFold(rest, "www.") {
		n = urlExtent(rest)
		if n <= len("www.") || !isDomainish(rest[4:n]) {
			return 0, "", false
		}
		return n, "http://" + string(rest[:n]), true
	}
	if n, ok := emailExtent(rest); ok {
		return n, "mailto:" + string(rest[:n]), true
	}
	return 0, "", false
}

// urlExtent measures a bare URL and trims the punctuation that conventionally
// follows one rather than belonging to it.
func urlExtent(b []byte) int {
	n := 0
	for n < len(b) {
		c := b[n]
		if c <= ' ' || c == 0x7f || c == '<' || c == '>' || c == '[' || c == ']' || c == '`' {
			break
		}
		n++
	}
	for n > 0 {
		switch c := b[n-1]; c {
		case '?', '!', '.', ',', ':', '*', '_', '~', '\'', '"':
			n--
			continue
		case ')':
			if bytes.Count(b[:n], []byte("(")) >= bytes.Count(b[:n], []byte(")")) {
				return n
			}
			n--
			continue
		case ';':
			// A trailing entity reference is not part of the address.
			j := n - 1
			for j > 0 && (isASCIILetter(b[j-1]) || isASCIIDigit(b[j-1]) || b[j-1] == '#') {
				j--
			}
			if j > 0 && b[j-1] == '&' {
				n = j - 1
				continue
			}
			return n
		}
		return n
	}
	return n
}

// emailExtent measures a bare email address.
func emailExtent(b []byte) (int, bool) {
	i := 0
	for i < len(b) && isEmailLocal(b[i]) {
		i++
	}
	if i == 0 || i >= len(b) || b[i] != '@' {
		return 0, false
	}
	j := i + 1
	dots := 0
	for j < len(b) {
		c := b[j]
		if c == '.' {
			dots++
		} else if !isASCIILetter(c) && !isASCIIDigit(c) && c != '-' && c != '_' {
			break
		}
		j++
	}
	for j > i+1 && (b[j-1] == '.' || b[j-1] == '-' || b[j-1] == '_') {
		if b[j-1] == '.' {
			dots--
		}
		j--
	}
	if dots < 1 || j == i+1 {
		return 0, false
	}
	return j, true
}

func isEmailBody(b []byte) bool {
	n, ok := emailExtent(b)
	return ok && n == len(b)
}

func isDomainish(b []byte) bool {
	return len(b) > 0 && bytes.IndexByte(b, '.') >= 0
}

func isEmailLocal(c byte) bool {
	return isASCIILetter(c) || isASCIIDigit(c) || c == '.' || c == '-' || c == '_' || c == '+'
}

// isURLBoundaryByte reports the bytes that, immediately before a candidate,
// mean the candidate is part of a longer token rather than a new one.
func isURLBoundaryByte(c byte) bool {
	return isASCIILetter(c) || isASCIIDigit(c) || c == '_' || c == '-' || c == '.' ||
		c == '+' || c == '@' || c == '/' || c == ':'
}

func isASCIILetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func isASCIIDigit(c byte) bool  { return c >= '0' && c <= '9' }

func hasPrefixFold(b []byte, s string) bool {
	if len(b) < len(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := b[i]
		if isASCIILetter(c) {
			c |= 0x20
		}
		if c != s[i] {
			return false
		}
	}
	return true
}
