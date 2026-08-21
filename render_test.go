package mdterm

import (
	"strings"
	"testing"
)

// wantRender checks the visible structure of an input rendered without colour.
func wantRender(t *testing.T, input, want string) {
	t.Helper()
	if got := renderOf(t, input); got != want {
		t.Errorf("input %q\n got: %q\nwant: %q", input, got, want)
	}
}

func TestBlockSpacing(t *testing.T) {
	// One blank line separates major blocks, and there is none at the end.
	wantRender(t, "one\n\ntwo\n", "one\n\ntwo\n")
	wantRender(t, "one\n", "one\n")
	wantRender(t, "# Title\n\ntext\n", "# Title\n\ntext\n")
	wantRender(t, "text\n\n# Title\n", "text\n\n# Title\n")
	// Extra blank lines in the source collapse to one separator.
	wantRender(t, "one\n\n\n\n\ntwo\n", "one\n\ntwo\n")
	// A document of blank lines produces nothing.
	wantRender(t, "\n\n\n", "")
	// Soft breaks inside a paragraph are line breaks, not separators.
	wantRender(t, "one\ntwo\n", "one\ntwo\n")
}

func TestHeadingPresentation(t *testing.T) {
	// Every level keeps its hashes (spec §12.2).
	wantRender(t, "# One\n", "# One\n")
	wantRender(t, "## Two\n", "## Two\n")
	wantRender(t, "###### Six\n", "###### Six\n")
	// An empty heading has no visible content, so it adds no line.
	wantRender(t, "#\n", "")
	wantRender(t, "#\n\ntext\n", "text\n")
}

func TestThematicBreakPresentation(t *testing.T) {
	wantRender(t, "***\n", strings.Repeat("─", 16)+"\n")
	wantRender(t, "a\n\n---\n\nb\n", "a\n\n"+strings.Repeat("─", 16)+"\n\nb\n")
}

func TestCodeBlockPresentation(t *testing.T) {
	// A language word is shown on its own line above the code (spec §12.7).
	wantRender(t, "```go\nx := 1\n```\n", "go\nx := 1\n")
	wantRender(t, "```\nplain\n```\n", "plain\n")
	wantRender(t, "    indented\n", "indented\n")
	// An empty code block stays visible.
	wantRender(t, "```\n```\n", emptyCodeMarker+"\n")
	wantRender(t, "```py\n```\n", "py\n"+emptyCodeMarker+"\n")
	// Interior blank lines survive; trailing ones do not.
	wantRender(t, "    a\n\n    b\n\n\n", "a\n\nb\n")
}

func TestMixedDocument(t *testing.T) {
	input := "# Title\n\nProse over\ntwo lines.\n\n---\n\n```js\nlet x = 1;\n```\n\ntail\n"
	want := "# Title\n\nProse over\ntwo lines.\n\n" + strings.Repeat("─", 16) + "\n\njs\nlet x = 1;\n\ntail\n"
	wantRender(t, input, want)
}

// stripSGR removes ANSI escape sequences so styled and plain output can be
// compared for visible equality.
func stripSGR(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= '@' && s[j] <= '~') {
				j++
			}
			i = j + 1
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// stripOSC removes OSC 8 hyperlink sequences, which carry no visible text.
func stripOSC(s string) string {
	for {
		i := strings.Index(s, osc8Prefix)
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], osc8Suffix)
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + s[i+j+len(osc8Suffix):]
	}
}

// Styling must not change what is visible, and an all-empty theme must render
// the same structure (spec §15).
func TestThemesAgreeOnVisibleText(t *testing.T) {
	input := "# Title\n\n## Sub\n\ntext\n\n---\n\n```go\ncode line\n```\n\n    indented\n\n#\n\n```\n```\n\ntail\n"
	plain := renderThemed(t, input, PlainTheme)
	for _, theme := range []Theme{DarkTheme, LightTheme} {
		if got := stripSGR(renderThemed(t, input, theme)); got != plain {
			t.Errorf("%s theme changed the visible text\n got: %q\nwant: %q", theme.Name, got, plain)
		}
	}
}

func TestHeadingStyles(t *testing.T) {
	for _, input := range []string{"# Title\n", "## Sub\n"} {
		got := renderThemed(t, input, DarkTheme)
		want := DarkTheme.Heading.On + strings.TrimSuffix(input, "\n") + DarkTheme.Heading.Off + "\n"
		if got != want {
			t.Errorf("input %q: got %q, want %q", input, got, want)
		}
	}
}

// Each code line carries its own styling, so no style spans a line ending.
func TestCodeStyleIsPerLine(t *testing.T) {
	got := renderThemed(t, "```\none\ntwo\n```\n", DarkTheme)
	on, off := DarkTheme.CodeBlock.On, DarkTheme.CodeBlock.Off
	want := on + "one" + off + "\n" + on + "two" + off + "\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if strings.Contains(line, on) && !strings.HasSuffix(line, off) {
			t.Errorf("line %q leaves a style open", line)
		}
	}
}

// The separator is emitted lazily, ahead of the next block's content, and never
// merely because the document ended (spec §11.4).
func TestSeparatorIsLazy(t *testing.T) {
	var sink sinkRecorder
	s := New(&sink, WithTheme(PlainTheme))
	if _, err := s.Write([]byte("first\n\n")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != "first\n" {
		t.Errorf("separator was emitted before the next block: %q", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != "first\n" {
		t.Errorf("separator leaked at end of document: %q", got)
	}
}
