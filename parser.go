package mdterm

import (
	"bytes"
	"io"
)

// Parser implements io.Writer so callers can stream markdown into it.
// It buffers until a block boundary is reached and then renders that block
// to the underlying writer. It also exposes Render for non-streaming input.
type Parser struct {
	w     io.Writer
	buf   bytes.Buffer
	theme Theme
}

// New returns a Parser that writes formatted output to w using the default theme.
// The default theme is automatically detected based on terminal background color.
func New(w io.Writer) *Parser {
	return &Parser{
		w:     w,
		theme: DefaultTheme,
	}
}

// NewWithTheme returns a Parser that writes formatted output to w using the specified theme.
func NewWithTheme(w io.Writer, theme Theme) *Parser {
	return &Parser{
		w:     w,
		theme: theme,
	}
}

// Render formats a complete markdown string and writes to the parser's writer.
func (p *Parser) Render(s string) error {
	// Collapse multiple consecutive newlines to max 2
	collapsed := collapseNewlines([]byte(s))
	// write into buffer and force block processing by ensuring double newline
	p.buf.Write(collapsed)
	p.buf.WriteString("\n\n")
	for {
		blk, ok := p.nextBlock()
		if !ok {
			break
		}
		if err := p.renderBlock(blk); err != nil {
			return err
		}
	}
	return nil
}

// Write accepts arbitrary bytes (streaming input). It buffers until blocks
// are complete and then renders them. It returns len(p) if accepted.
func (p *Parser) Write(data []byte) (int, error) {
	// Collapse multiple consecutive newlines to max 2
	collapsed := collapseNewlines(data)
	p.buf.Write(collapsed)
	for {
		blk, ok := p.nextBlock()
		if !ok {
			break
		}
		if err := p.renderBlock(blk); err != nil {
			return len(data), err
		}
	}
	return len(data), nil
}

// nextBlock inspects the buffer for the next complete markdown block.
// It returns the block (including its terminating newlines) and true if
// a complete block was available. Otherwise returns false.
func (p *Parser) nextBlock() (string, bool) {
	b := p.buf.Bytes()
	if len(b) == 0 {
		return "", false
	}

	// skip leading newlines when checking certain constructs
	trimmedLeft := bytes.TrimLeft(b, "\n")
	lead := len(b) - len(trimmedLeft)

	// 1) fenced code block starting with ```
	if bytes.HasPrefix(trimmedLeft, []byte("```")) {
		// find the first opening fence position (relative to b)
		openPos := lead
		// search for a closing fence '```' after the opening fence
		if idx := bytes.Index(b[openPos+3:], []byte("```")); idx != -1 {
			// idx is relative to b[openPos+3:]; compute absolute position of the closing fence start
			closeStart := openPos + 3 + idx
			// include any leading newline before the closing fence if present
			end := closeStart + 3
			// if there's a newline immediately after closing fence include it
			if end < len(b) && b[end] == '\n' {
				end++
			}
			blk := string(b[:end])
			p.buf.Next(end)
			return blk, true
		}
		// not found yet - maybe the buffer ends with a partial closing fence; wait for more
		return "", false
	}

	// 2) setext (underlined) headers: two-line pattern: text\n=== or ---\n
	if nl := bytes.IndexByte(b, '\n'); nl != -1 {
		// ensure second line present
		if nl2 := bytes.IndexByte(b[nl+1:], '\n'); nl2 != -1 {
			second := bytes.TrimSpace(b[nl+1 : nl+1+nl2])
			if len(second) > 0 {
				ok := true
				for i := 0; i < len(second); i++ {
					if second[i] != '=' && second[i] != '-' {
						ok = false
						break
					}
				}
				if ok {
					end := nl + 1 + nl2 + 1
					blk := string(b[:end])
					p.buf.Next(end)
					return blk, true
				}
			}
		}
	}

	// 3) ATX header (starts with #) - single line
	if len(trimmedLeft) > 0 && trimmedLeft[0] == '#' {
		if i := bytes.IndexByte(trimmedLeft, '\n'); i != -1 {
			end := lead + i + 1
			blk := string(b[:end])
			p.buf.Next(end)
			return blk, true
		}
		return "", false
	}

	// 4) lists and pre-list single-line paragraphs
	// Split into lines once for multiple checks
	lines := bytes.Split(b, []byte("\n"))
	// find first non-empty line index
	start := 0
	for start < len(lines) && len(bytes.TrimSpace(lines[start])) == 0 {
		start++
	}
	// If the first non-empty line is NOT a list line but the next non-empty line IS,
	// flush the first line as a paragraph to avoid blocking the list.
	if start < len(lines) && !isListLine(string(lines[start])) {
		next := start + 1
		for next < len(lines) && len(bytes.TrimSpace(lines[next])) == 0 {
			next++
		}
		if next < len(lines) && isListLine(string(lines[next])) {
			// compute byte length through the end of the 'start' line (single newline)
			pos := 0
			seen := 0
			for pos < len(b) {
				if b[pos] == '\n' {
					seen++
					if seen > start {
						pos++
						break
					}
				}
				pos++
			}
			if pos > len(b) {
				pos = len(b)
			}
			if pos <= 0 {
				return "", false
			}
			blk := string(b[:pos])
			p.buf.Next(pos)
			return blk, true
		}
	}
	// Now, if starting line is a list line, gather consecutive list lines
	if start < len(lines) && isListLine(string(lines[start])) {
		endLine := start
		// Do not include the last line unless the buffer ends with a newline
		hasTerminatingNL := len(b) > 0 && b[len(b)-1] == '\n'
		maxLine := len(lines)
		if !hasTerminatingNL {
			maxLine = len(lines) - 1
		}
		for endLine < maxLine && len(bytes.TrimSpace(lines[endLine])) > 0 && isListLine(string(lines[endLine])) {
			endLine++
		}
		// build block: compute byte length up to endLine-th newline (if present)
		pos := 0
		count := 0
		for pos < len(b) && count < endLine {
			if b[pos] == '\n' {
				count++
			}
			pos++
		}
		length := pos
		if length > len(b) {
			length = len(b)
		}
		if length <= 0 {
			return "", false
		}
		blk := string(b[:length])
		p.buf.Next(length)
		return blk, true
	}

	// 5) paragraphs and other blocks end with two newlines
	if idx := bytes.Index(b, []byte("\n\n")); idx != -1 {
		end := idx + 2
		blk := string(b[:end])
		p.buf.Next(end)
		return blk, true
	}

	return "", false
}

// renderBlock dispatches to rendering functions implemented in render.go
func (p *Parser) renderBlock(block string) error {
	trim := bytes.TrimLeft([]byte(block), "\n")
	// fenced
	if bytes.HasPrefix(trim, []byte("```")) {
		return p.renderFence(string(trim))
	}
	// atx header
	if len(trim) > 0 && trim[0] == '#' {
		return p.renderHeader(string(trim))
	}
	// setext (underlined) header: check first two lines
	if i := bytes.IndexByte(trim, '\n'); i != -1 {
		if j := bytes.IndexByte(trim[i+1:], '\n'); j != -1 {
			second := bytes.TrimSpace(trim[i+1 : i+1+j])
			if len(second) > 0 {
				ok := true
				for k := 0; k < len(second); k++ {
					if second[k] != '=' && second[k] != '-' {
						ok = false
						break
					}
				}
				if ok {
					return p.renderUnderlinedHeader(string(trim[:i+1+j+1]))
				}
			}
		}
	}
	// list
	if isListLine(firstLine(string(block))) {
		return p.renderList(block)
	}
	// paragraph
	return p.renderParagraph(block)
}

// helper to get first non-empty line
func firstLine(s string) string {
	for len(s) > 0 && s[0] == '\n' {
		s = s[1:]
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}

// isListLine checks a single line for the simple list item pattern described
func isListLine(line string) bool {
	// skip leading spaces
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return false
	}
	if line[i] == '-' || line[i] == '*' || line[i] == '+' {
		// require space after marker
		if i+1 < len(line) && (line[i+1] == ' ' || line[i+1] == '\t') {
			return true
		}
		return false
	}
	// numbered
	j := i
	for j < len(line) && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	if j > i && j < len(line) && line[j] == '.' {
		if j+1 < len(line) && (line[j+1] == ' ' || line[j+1] == '\t') {
			return true
		}
	}
	return false
}

// collapseNewlines reduces sequences of more than 2 newlines to exactly 2 newlines
func collapseNewlines(data []byte) []byte {
	result := make([]byte, 0, len(data))
	newlineCount := 0

	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			newlineCount++
			if newlineCount <= 2 {
				result = append(result, '\n')
			}
		} else {
			newlineCount = 0
			result = append(result, data[i])
		}
	}

	return result
}
