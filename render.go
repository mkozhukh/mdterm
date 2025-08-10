package mdterm

import (
	"bufio"
	"bytes"
	"io"
	"strings"
)

// Colors holds ANSI sequences for different markdown elements. Users can override
// mdterm.Colors to customize exact colors/styles used during rendering.
var Colors = struct {
	Reset  string
	Bold   string
	Italic string
	Blue   string
	Cyan   string
	Yellow string
}{
	Reset:  "\x1b[0m",
	Bold:   "\x1b[1m",
	Italic: "\x1b[3m",
	Blue:   "\x1b[34m",
	Cyan:   "\x1b[36m",
	Yellow: "\x1b[33m",
}

func (p *Parser) renderFence(s string) error {
	w := p.w
	// print fence marker in cyan
	if _, err := io.WriteString(w, Colors.Cyan+"```"+Colors.Reset+"\n"); err != nil {
		return err
	}
	// strip leading/trailing fences if present (handle optional surrounding newline)
	body := s
	if strings.HasPrefix(body, "```") {
		body = body[3:]
	} else if strings.HasPrefix(body, "\n```") {
		body = body[4:]
	}
	// strip closing fence - check for ``` with optional trailing newline
	if strings.HasSuffix(body, "```\n") {
		body = body[:len(body)-4]
	} else if strings.HasSuffix(body, "```") {
		body = body[:len(body)-3]
	}
	// trim one leading/trailing newline so we don't print an extra blank line
	body = strings.TrimPrefix(body, "\n")
	body = strings.TrimSuffix(body, "\n")
	// write body as monospaced (use yellow)
	if _, err := io.WriteString(w, Colors.Yellow+body+Colors.Reset+"\n"); err != nil {
		return err
	}
	// closing fence and a blank line after code block
	if _, err := io.WriteString(w, Colors.Cyan+"```"+Colors.Reset+"\n\n"); err != nil {
		return err
	}
	return nil
}

func (p *Parser) renderHeader(s string) error {
	w := p.w
	s = strings.TrimLeft(s, "\n")
	if i := strings.IndexByte(s, '\n'); i != -1 {
		s = s[:i]
	}
	lvl := 0
	for i := 0; i < len(s) && s[i] == '#'; i++ {
		lvl++
	}
	if lvl == 0 {
		lvl = 1
	}
	text := strings.TrimSpace(s[lvl:])
	prefix := strings.Repeat("#", lvl)
	if _, err := io.WriteString(w, Colors.Blue+prefix+Colors.Reset+" "); err != nil {
		return err
	}
	if _, err := io.WriteString(w, Colors.Bold+text+Colors.Reset+"\n\n"); err != nil {
		return err
	}
	return nil
}

func (p *Parser) renderUnderlinedHeader(s string) error {
	w := p.w
	s = strings.TrimLeft(s, "\n")
	if i := strings.IndexByte(s, '\n'); i != -1 {
		text := strings.TrimSpace(s[:i])
		underline := strings.TrimSpace(s[i+1:])
		lvl := 1
		if len(underline) > 0 && underline[0] == '-' {
			lvl = 2
		}
		prefix := strings.Repeat("#", lvl)
		if _, err := io.WriteString(w, Colors.Blue+prefix+Colors.Reset+" "); err != nil {
			return err
		}
		if _, err := io.WriteString(w, Colors.Bold+text+Colors.Reset+"\n\n"); err != nil {
			return err
		}
	}
	return nil
}

func (p *Parser) renderParagraph(s string) error {
	w := p.w
	s = strings.Trim(s, "\n")
	s = renderInlines(s)
	if _, err := io.WriteString(w, s+"\n\n"); err != nil {
		return err
	}
	return nil
}

func (p *Parser) renderList(s string) error {
	w := p.w
	// split into lines and render each list item; support nesting by indent
	s = strings.Trim(s, "\n")
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		// count indent (spaces)
		indent := 0
		for i := 0; i < len(line) && line[i] == ' '; i++ {
			indent++
		}
		trim := strings.TrimLeft(line, " \t")
		marker := "•"
		if len(trim) > 0 && (trim[0] == '-' || trim[0] == '*' || trim[0] == '+') {
			trim = strings.TrimLeft(trim[1:], " \t")
		} else {
			// numbered?
			i := 0
			for i < len(trim) && trim[i] >= '0' && trim[i] <= '9' {
				i++
			}
			if i > 0 && i < len(trim) && trim[i] == '.' {
				marker = trim[:i+1]
				trim = strings.TrimLeft(trim[i+1:], " \t")
			}
		}
		trim = renderInlines(trim)
		// indent by two spaces per level
		level := indent / 2
		pad := strings.Repeat("  ", level)
		if _, err := io.WriteString(w, pad+Colors.Bold+marker+Colors.Reset+" "+trim+"\n"); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	return nil
}

// renderInlines performs simple inline formatting: **bold**, *italic*, `code`, [text](url)
func renderInlines(s string) string {
	var out bytes.Buffer
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c == '`' {
			j := i + 1
			for j < len(b) && b[j] != '`' {
				j++
			}
			if j < len(b) {
				out.WriteString(Colors.Yellow)
				out.Write(b[i+1 : j])
				out.WriteString(Colors.Reset)
				i = j
				continue
			}
			out.WriteByte(c)
			continue
		}
		if c == '*' {
			// bold **
			if i+1 < len(b) && b[i+1] == '*' {
				j := i + 2
				for j+1 < len(b) {
					if b[j] == '*' && b[j+1] == '*' {
						break
					}
					j++
				}
				if j+1 < len(b) && b[j] == '*' && b[j+1] == '*' {
					out.WriteString(Colors.Bold)
					out.Write(b[i+2 : j])
					out.WriteString(Colors.Reset)
					i = j + 1
					continue
				}
			}
			// italic
			j := i + 1
			for j < len(b) && b[j] != '*' {
				j++
			}
			if j < len(b) {
				out.WriteString(Colors.Italic)
				out.Write(b[i+1 : j])
				out.WriteString(Colors.Reset)
				i = j
				continue
			}
			out.WriteByte(c)
			continue
		}
		if c == '[' {
			j := i + 1
			for j < len(b) && b[j] != ']' {
				j++
			}
			if j < len(b) && j+1 < len(b) && b[j+1] == '(' {
				k := j + 2
				for k < len(b) && b[k] != ')' {
					k++
				}
				if k < len(b) {
					text := string(b[i+1 : j])
					url := string(b[j+2 : k])
					out.WriteString(Colors.Blue)
					out.WriteString(text)
					out.WriteString(Colors.Reset)
					out.WriteString(" (" + url + ")")
					i = k
					continue
				}
			}
			out.WriteByte(c)
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}
