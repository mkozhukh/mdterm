package main

import (
	"io"
	"os"
	"strings"

	"github.com/mkozhukh/mdterm"
)

func main() {
	p := mdterm.New(os.Stdout)
	if len(os.Args) > 1 {
		// render arguments as one complete markdown string
		text := strings.Join(os.Args[1:], " ")
		_ = p.Render(text)
		return
	}
	// no args: read from stdin and stream into parser
	_, _ = io.Copy(p, os.Stdin)
	// flush any remaining buffered content by forcing a render pass
	_ = p.Render("")
}
