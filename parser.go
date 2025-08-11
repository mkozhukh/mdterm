package mdterm

import (
	"bytes"
	"io"
)

type BlockType int

const (
	BlockUnknown BlockType = iota
	BlockFence
	BlockATXHeader
	BlockList
	BlockParagraph
)

type BlockState struct {
	Type      BlockType
	StartPos  int
	EndPos    int
}

// Parser implements io.Writer so callers can stream markdown into it.
// It buffers until a block boundary is reached and then renders that block
// to the underlying writer. It also exposes Render for non-streaming input.
type Parser struct {
	w     io.Writer
	buf   bytes.Buffer
	theme Theme
	state *BlockState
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
	// write into buffer and force block processing by ensuring double newline
	p.buf.Write([]byte(s))
	p.buf.WriteString("\n\n")
	return p.processBuffer()
}

// Write accepts arbitrary bytes (streaming input). It buffers until blocks
// are complete and then renders them. It returns len(p) if accepted.
func (p *Parser) Write(data []byte) (int, error) {
	p.buf.Write(data)
	if err := p.processBuffer(); err != nil {
		return len(data), err
	}
	return len(data), nil
}

// processBuffer tries to detect and render complete blocks from the buffer
func (p *Parser) processBuffer() error {
	for {
		if !p.detectAndRenderBlock() {
			break
		}
	}
	return nil
}

// detectAndRenderBlock tries to detect the next block type and render it if complete
func (p *Parser) detectAndRenderBlock() bool {
	b := p.buf.Bytes()
	if len(b) == 0 {
		return false
	}

	// If we have a state, check if we can complete the current block
	if p.state != nil {
		if complete := p.checkBlockComplete(b); complete {
			// Extract and render the block
			block := string(b[:p.state.EndPos])
			p.buf.Next(p.state.EndPos)
			p.renderBlock(p.state.Type, block)
			p.state = nil
			return true
		}
		// Block not complete yet, wait for more data
		return false
	}

	// No active state, try to detect a new block type
	blockType := p.detectBlockType(b)
	if blockType == BlockUnknown {
		// Can't detect type yet, wait for more data
		return false
	}

	// Set the state for the detected block
	p.state = &BlockState{
		Type:     blockType,
		StartPos: 0,
	}

	// Check if the block is already complete
	if complete := p.checkBlockComplete(b); complete {
		// Block is complete, render it immediately
		block := string(b[:p.state.EndPos])
		p.buf.Next(p.state.EndPos)
		p.renderBlock(p.state.Type, block)
		p.state = nil
		return true
	}

	// Block detected but not complete, wait for more data
	return false
}

// detectBlockType examines the buffer to determine what type of block starts here
func (p *Parser) detectBlockType(b []byte) BlockType {
	trimmed := bytes.TrimLeft(b, "\n")
	if len(trimmed) == 0 {
		return BlockUnknown
	}

	// Check for fenced code block
	if bytes.HasPrefix(trimmed, []byte("```")) {
		return BlockFence
	}

	// Check for ATX header
	if trimmed[0] == '#' {
		return BlockATXHeader
	}

	// Check for list - only check if the first non-empty line is a list
	lines := bytes.Split(b, []byte("\n"))
	firstNonEmpty := -1
	for i, line := range lines {
		if len(bytes.TrimSpace(line)) > 0 {
			firstNonEmpty = i
			break
		}
	}
	
	if firstNonEmpty >= 0 && isListLine(string(lines[firstNonEmpty])) {
		return BlockList
	}

	// For streaming: be conservative about detecting paragraphs
	// Don't decide on paragraph if buffer is too small and could be a list or other block
	if len(trimmed) < 5 && (len(lines) == 1 || (len(lines) == 2 && len(lines[1]) == 0)) {
		// Buffer too small, could be incomplete list marker or other block start
		// Check for potential list/block markers
		str := string(trimmed)
		// Skip leading whitespace
		i := 0
		for i < len(str) && (str[i] == ' ' || str[i] == '\t') {
			i++
		}
		if i >= len(str) {
			// Only whitespace - wait for more data
			return BlockUnknown
		}
		// Could be a list marker or setext underline
		if str[i] == '-' || str[i] == '*' || str[i] == '+' || str[i] == '=' {
			return BlockUnknown // Wait for more data
		}
		// Could be a numbered list
		if str[i] >= '0' && str[i] <= '9' {
			return BlockUnknown // Wait for more data
		}
	}

	// Default to paragraph if we have enough content
	if len(trimmed) > 0 {
		return BlockParagraph
	}

	return BlockUnknown
}

// checkBlockComplete checks if the current block type has found its end
func (p *Parser) checkBlockComplete(b []byte) bool {
	switch p.state.Type {
	case BlockFence:
		return p.checkFenceComplete(b)
	case BlockATXHeader:
		return p.checkATXComplete(b)
	case BlockList:
		return p.checkListComplete(b)
	case BlockParagraph:
		return p.checkParagraphComplete(b)
	default:
		return false
	}
}

// checkFenceComplete checks if a fenced code block is complete
func (p *Parser) checkFenceComplete(b []byte) bool {
	trimmed := bytes.TrimLeft(b, "\n")
	lead := len(b) - len(trimmed)
	openPos := lead

	// Search for closing fence after the opening
	if idx := bytes.Index(b[openPos+3:], []byte("```")); idx != -1 {
		closeStart := openPos + 3 + idx
		end := closeStart + 3
		// Include newline after closing fence if present
		if end < len(b) && b[end] == '\n' {
			end++
		}
		p.state.EndPos = end
		return true
	}
	return false
}

// checkATXComplete checks if an ATX header (# header) is complete
func (p *Parser) checkATXComplete(b []byte) bool {
	trimmed := bytes.TrimLeft(b, "\n")
	lead := len(b) - len(trimmed)
	
	if i := bytes.IndexByte(trimmed, '\n'); i != -1 {
		p.state.EndPos = lead + i + 1
		return true
	}
	return false
}


// checkListComplete checks if a list block is complete
func (p *Parser) checkListComplete(b []byte) bool {
	lines := bytes.Split(b, []byte("\n"))
	
	// Find where the list starts
	start := 0
	for start < len(lines) && len(bytes.TrimSpace(lines[start])) == 0 {
		start++
	}
	
	// Find where the list ends
	endLine := start
	hasBlankLine := false
	hasNonListLine := false
	
	for i := start; i < len(lines); i++ {
		line := lines[i]
		trimmed := bytes.TrimSpace(line)
		
		// Handle trailing newline edge case
		if i == len(lines)-1 && len(line) == 0 {
			if !bytes.HasSuffix(b, []byte("\n\n")) {
				continue
			}
		}
		
		if len(trimmed) == 0 {
			hasBlankLine = true
			// Check if there's content after this blank line
			if i+1 < len(lines) {
				nextTrimmed := bytes.TrimSpace(lines[i+1])
				if len(nextTrimmed) > 0 && !isListLine(string(lines[i+1])) {
					// Non-list content after blank - list ends here
					endLine = i + 1
					break
				}
			}
			endLine = i + 1
			break
		} else if !isListLine(string(line)) {
			// Non-list line - list ends here
			hasNonListLine = true
			endLine = i
			break
		}
		endLine = i + 1
	}
	
	// Check if we have a clear end marker
	if hasBlankLine || hasNonListLine || bytes.HasSuffix(b, []byte("\n\n")) {
		// Calculate byte position
		pos := 0
		count := 0
		for pos < len(b) && count < endLine {
			if b[pos] == '\n' {
				count++
			}
			pos++
		}
		if pos > 0 {
			p.state.EndPos = pos
			return true
		}
	}
	
	return false
}

// checkParagraphComplete checks if a paragraph is complete
func (p *Parser) checkParagraphComplete(b []byte) bool {
	// A paragraph ends with \n\n or when a list starts after it
	if idx := bytes.Index(b, []byte("\n\n")); idx != -1 {
		p.state.EndPos = idx + 2
		return true
	}
	
	// Check if there's a list starting after the paragraph
	lines := bytes.Split(b, []byte("\n"))
	for i, line := range lines {
		if i == 0 {
			// First line is the paragraph content
			continue
		}
		if isListLine(string(line)) {
			// Found a list item - paragraph ends at the previous newline
			// Calculate byte position of the end of line i-1
			pos := 0
			count := 0
			for pos < len(b) && count < i {
				if b[pos] == '\n' {
					count++
				}
				pos++
			}
			if pos > 0 {
				p.state.EndPos = pos
				return true
			}
		}
	}
	
	return false
}

// renderBlock dispatches to the appropriate rendering function
func (p *Parser) renderBlock(blockType BlockType, block string) error {
	trim := bytes.TrimLeft([]byte(block), "\n")
	
	switch blockType {
	case BlockFence:
		return p.renderFence(string(trim))
	case BlockATXHeader:
		return p.renderHeader(string(trim))
	case BlockList:
		return p.renderList(block)
	case BlockParagraph:
		// Check if this paragraph is actually a setext header
		lines := bytes.Split(trim, []byte("\n"))
		if len(lines) >= 2 {
			// Find first non-empty line
			firstIdx := -1
			for i, line := range lines {
				if len(bytes.TrimSpace(line)) > 0 {
					firstIdx = i
					break
				}
			}
			
			if firstIdx >= 0 && firstIdx+1 < len(lines) {
				first := bytes.TrimSpace(lines[firstIdx])
				second := bytes.TrimSpace(lines[firstIdx+1])
				
				// Check if it's a setext header pattern
				if len(first) > 0 && isSetextUnderline(second) {
					// This is a setext header, render it as such
					return p.renderUnderlinedHeader(block)
				}
			}
		}
		// Regular paragraph
		return p.renderParagraph(block)
	default:
		return p.renderParagraph(block)
	}
}

// isSetextUnderline checks if a line is all = or - characters
func isSetextUnderline(line []byte) bool {
	if len(line) == 0 {
		return false
	}
	char := line[0]
	if char != '=' && char != '-' {
		return false
	}
	for i := 1; i < len(line); i++ {
		if line[i] != char {
			return false
		}
	}
	return true
}

// isListLine checks a single line for the simple list item pattern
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

