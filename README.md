# mdterm

A lightweight Go library for rendering Markdown to terminal
Designed specifically for streaming scenarios like LLM responses, where markdown is generated incrementally.

## Installation

```bash
go get github.com/mkozhukh/mdterm
```

## Usage

### Basic Example

```go
package main

import (
    "os"
    "github.com/mkozhukh/mdterm"
)

func main() {
    p := mdterm.New(os.Stdout)
    
    // Render complete markdown
    p.Render("# Hello\n\nThis is **bold** text with `code`.")
    
    // Or stream markdown pieces
    p.Write([]byte("## Streaming Header\n"))
    p.Write([]byte("Content appears as blocks complete.\n\n"))
}
```

### Streaming LLM Responses

```go
// Perfect for streaming LLM responses
parser := mdterm.New(os.Stdout)

// As chunks arrive from the LLM...
for chunk := range llmResponseChannel {
    parser.Write([]byte(chunk))
    // Blocks render immediately when complete!
}
```

## Supported Markdown

The library supports a focused subset of Markdown, optimized for terminal display:

- **Headers** - ATX (`# Header`) and Setext (underlined) styles
- **Emphasis** - Bold (`**text**`) and italic (`*text*`)
- **Code** - Inline `` `code` `` and fenced code blocks
- **Links** - `[text](url)` displayed as "text (url)"
- **Lists** - Unordered (`-`, `*`, `+`) and ordered (`1.`) with nesting

## How It Works

Unlike traditional markdown parsers that require the complete document, mdterm:

1. **Buffers incrementally** - Accumulates input until a complete block is detected
2. **Renders immediately** - Outputs formatted text as soon as a block boundary is found
3. **Maintains state** - Handles partial blocks across multiple write calls

## Customization

### Colors

Customize the color scheme by modifying the `Colors` variable:

```go
mdterm.Colors = struct {
    Reset  string
    Bold   string
    Italic string
    Blue   string
    Cyan   string
    Yellow string
}{
    Reset:  "\x1b[0m",
    Bold:   "\x1b[1;92m",  // Bright green bold
    Italic: "\x1b[3;96m",  // Bright cyan italic
    Blue:   "\x1b[94m",    // Bright blue
    Cyan:   "\x1b[96m",    // Bright cyan
    Yellow: "\x1b[93m",    // Bright yellow
}
```

## CLI Tool

A simple CLI tool is included for testing:

```bash
# From file
cat document.md | go run cmd/mdterm/main.go

# Direct input
go run cmd/mdterm/main.go "# Title" "Some **bold** text"
```

## Limitations

This library is intentionally limited in scope:

- No tables, images, or HTML support
- No blockquotes or horizontal rules
- Basic link rendering (no reference-style links)
- No syntax highlighting in code blocks

For complex markdown rendering needs, consider full-featured parsers like Goldmark or Blackfriday.

## License

MIT

