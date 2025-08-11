package mdterm

import (
	"bytes"
	"strings"
	"testing"
)

func TestRenderSimple(t *testing.T) {
	var buf bytes.Buffer
	p := New(&buf)
	input := "# Title\n\nThis is **bold** and *italic* with a [link](https://example.com).\n\n"
	if err := p.Render(input); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "#") || !strings.Contains(out, "bold") || !strings.Contains(out, "italic") || !strings.Contains(out, "example.com") {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestRenderSetextHeader(t *testing.T) {
	var buf bytes.Buffer
	p := New(&buf)
	input := "Heading\n====\n\nSub\n----\n\n"
	if err := p.Render(input); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "Heading") || !strings.Contains(out, "Sub") {
		t.Fatalf("setext headers missing: %q", out)
	}
}

func TestRenderListNested(t *testing.T) {
	var buf bytes.Buffer
	p := New(&buf)
	input := "- item1\n  - nested\n- item2\n\n"
	if err := p.Render(input); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "item1") || !strings.Contains(out, "nested") || !strings.Contains(out, "item2") {
		t.Fatalf("list rendering failed: %q", out)
	}
}

func TestStreamWrite(t *testing.T) {
	var buf bytes.Buffer
	p := New(&buf)
	chunks := []string{"# Str\n", "This is `code` and **b**\n\n", "- a\n- b\n\n"}
	for _, c := range chunks {
		if _, err := p.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	out := buf.String()
	if !strings.Contains(out, "Str") || !strings.Contains(out, "code") || !strings.Contains(out, "a") {
		t.Fatalf("stream output unexpected: %q", out)
	}
}

func TestIncrementalStreamChecks(t *testing.T) {
	var buf bytes.Buffer
	p := New(&buf)
	// We'll push a header, then paragraph in pieces, and check output after each write
	if _, err := p.Write([]byte("# H")); err != nil {
		t.Fatal(err)
	}
	// header not complete yet (no newline), so buffer should be empty
	if out := buf.String(); out != "" {
		t.Fatalf("expected empty, got: %q", out)
	}

	if _, err := p.Write([]byte("eader\n")); err != nil {
		t.Fatal(err)
	}
	// now header should be rendered
	if out := buf.String(); !strings.Contains(out, "Header") {
		t.Fatalf("header not rendered: %q", out)
	}

	// reset buffer for clarity
	buf.Reset()

	// write paragraph in parts
	parts := []string{"This is ", "a para with ", "**bold** and ", "[link](http://x)", ".\n\nAnd a list:\n"}
	for i, ppart := range parts {
		if _, err := p.Write([]byte(ppart)); err != nil {
			t.Fatal(err)
		}
		// only when paragraph termination reached will output include the paragraph
		out := buf.String()
		if i < len(parts)-1 {
			// not complete yet
			if out != "" {
				t.Fatalf("expected no output before paragraph end, got: %q", out)
			}
		} else {
			// final part included paragraph termination; check content
			if !strings.Contains(out, "a para with") || !strings.Contains(out, "bold") || !strings.Contains(out, "http://x") {
				t.Fatalf("paragraph not rendered as expected: %q", out)
			}
		}
	}

	// now push list items piecewise - list should not render until complete
	buf.Reset()
	if _, err := p.Write([]byte("- item1\n- it")); err != nil {
		t.Fatal(err)
	}
	// The paragraph "And a list:" should be flushed when list is detected
	// but the list itself should wait for completion
	out := buf.String()
	if !strings.Contains(out, "And a list:") {
		t.Fatalf("expected paragraph to be flushed: %q", out)
	}
	if strings.Contains(out, "item1") {
		t.Fatalf("list should not be rendered yet: %q", out)
	}
	// finish second item with blank line to signal list end
	if _, err := p.Write([]byte("em2\n\n")); err != nil {
		t.Fatal(err)
	}
	// now the complete list should be rendered
	out = buf.String()
	if !strings.Contains(out, "item1") || !strings.Contains(out, "item2") {
		t.Fatalf("expected both items rendered: %q", out)
	}
}

// Test slow data arrival scenarios
func TestSlowDataNoExtraNewlines(t *testing.T) {
	tests := []struct {
		name   string
		chunks []string
		maxDoubleNewlines int
	}{
		{
			name: "header_slow",
			chunks: []string{
				"# Hel",
				"lo Wo",
				"rld\n",
				"\n",
			},
			maxDoubleNewlines: 1,
		},
		{
			name: "list_slow",
			chunks: []string{
				"- Fi",
				"rst it",
				"em\n",
				"- Sec",
				"ond i",
				"tem\n",
				"\n",
			},
			maxDoubleNewlines: 1,
		},
		{
			name: "mixed_content_slow",
			chunks: []string{
				"# Hea",
				"der\n",
				"\n",
				"Some ",
				"text\n",
				"\n",
				"- Li",
				"st it",
				"em 1\n",
				"- List",
				" item 2",
				"\n\n",
			},
			maxDoubleNewlines: 3, // header, paragraph, list ending
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			p := New(&buf)
			
			// Write chunks slowly
			for _, chunk := range tt.chunks {
				if _, err := p.Write([]byte(chunk)); err != nil {
					t.Fatal(err)
				}
			}
			
			output := buf.String()
			// Check for excessive newlines
			doubleNewlines := strings.Count(output, "\n\n")
			if doubleNewlines > tt.maxDoubleNewlines {
				t.Errorf("Too many double newlines: got %d, want <= %d\nOutput:\n%q", 
					doubleNewlines, tt.maxDoubleNewlines, output)
			}
			
			// Check for triple newlines (should never happen)
			if strings.Contains(output, "\n\n\n") {
				t.Errorf("Found triple newlines in output:\n%q", output)
			}
		})
	}
}

func TestCharByCharVsBulk(t *testing.T) {
	content := "# Header\n\nSome text with **bold** and *italic*.\n\n- List item 1\n- List item 2\n\n"
	
	// Bulk write
	var bulkBuf bytes.Buffer
	bulkP := New(&bulkBuf)
	if err := bulkP.Render(content); err != nil {
		t.Fatal(err)
	}
	bulkOutput := bulkBuf.String()
	
	// Character by character write
	var charBuf bytes.Buffer
	charP := New(&charBuf)
	for i := 0; i < len(content); i++ {
		if _, err := charP.Write([]byte{content[i]}); err != nil {
			t.Fatal(err)
		}
	}
	charOutput := charBuf.String()
	
	// Count newlines in each output
	bulkNewlines := strings.Count(bulkOutput, "\n")
	charNewlines := strings.Count(charOutput, "\n")
	
	// Allow small difference but not excessive
	diff := charNewlines - bulkNewlines
	if diff < 0 {
		diff = -diff
	}
	if diff > 2 {
		t.Errorf("Significant newline difference between bulk and char-by-char:\nBulk (%d newlines):\n%q\nChar (%d newlines):\n%q", 
			bulkNewlines, bulkOutput, charNewlines, charOutput)
	}
}
