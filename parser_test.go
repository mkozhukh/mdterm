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

	// now push list items piecewise and check incremental rendering per item
	buf.Reset()
	if _, err := p.Write([]byte("- item1\n- it")); err != nil {
		t.Fatal(err)
	}
	// no complete list rendered until blank line or items complete; but items are lines, so should have rendered both lines available
	out := buf.String()
	if !strings.Contains(out, "item1") {
		t.Fatalf("expected item1 rendered: %q", out)
	}
	// finish second item
	if _, err := p.Write([]byte("em2\n\n")); err != nil {
		t.Fatal(err)
	}
	out = buf.String()
	if !strings.Contains(out, "item2") {
		t.Fatalf("expected item2 rendered: %q", out)
	}
}
