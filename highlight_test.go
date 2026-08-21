package mdterm

import (
	"strings"
	"testing"
)

// Stage 10: incremental code highlighting (spec §12.7).

// codeOf returns the styled rendering of one fenced block's body, without the
// language label line, whose own style would otherwise be mistaken for a token.
func codeOf(t *testing.T, lang, body string) string {
	t.Helper()
	out := renderThemed(t, "```"+lang+"\n"+body+"```\n", DarkTheme)
	if lang != "" {
		if i := strings.IndexByte(out, '\n'); i >= 0 {
			out = out[i+1:]
		}
	}
	return out
}

func TestHighlightPreservesCodeBytes(t *testing.T) {
	bodies := map[string]string{
		"go":     "func main() {\n\tfmt.Println(\"hi\") // greet\n}\n",
		"python": "def f(x):\n    return '%s' % x  # note\n",
		"c":      "/* lead */ int n = 0;\nreturn n;\n",
		"js":     "const s = `a\nb`;\nlet r = /x+/;\n",
		"html":   "<!-- hidden\nstill -->\n<p>text</p>\n",
		"sql":    "select * from t where a = 'x';\n",
	}
	for lang, body := range bodies {
		in := "```" + lang + "\n" + body + "```\n"
		if got, want := stripSGR(renderThemed(t, in, DarkTheme)), renderOf(t, in); got != want {
			t.Errorf("%s: highlighting changed the code\n got: %q\nwant: %q", lang, got, want)
		}
		assertInvariant(t, in)
	}
}

func TestHighlightLanguageGate(t *testing.T) {
	body := "if x { return 1 }\n"
	// A recognised language styles its keywords.
	if got := codeOf(t, "rust", body); !strings.Contains(got, DarkTheme.Keyword.On) {
		t.Errorf("rust was not highlighted: %q", got)
	}
	// The gate is case-insensitive (spec §12.7).
	if got := codeOf(t, "Rust", body); !strings.Contains(got, DarkTheme.Keyword.On) {
		t.Errorf("the language gate is case sensitive: %q", got)
	}
	// An unsupported or absent language stays plain code.
	for _, lang := range []string{"", "brainfuck", "text"} {
		got := codeOf(t, lang, body)
		if strings.Contains(got, DarkTheme.Keyword.On) {
			t.Errorf("language %q should not highlight: %q", lang, got)
		}
	}
}

func TestHighlightMultilineConstructs(t *testing.T) {
	// A block comment that spans lines keeps its class on both of them.
	lines := strings.Split(strings.TrimSuffix(codeOf(t, "c", "/* one\ntwo */ int x;\n"), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two code lines, got %q", lines)
	}
	for _, line := range lines {
		if !strings.Contains(line, DarkTheme.Comment.On) {
			t.Errorf("comment class lost on %q", line)
		}
	}
	// So does a multiline raw string.
	lines = strings.Split(strings.TrimSuffix(codeOf(t, "js", "const a = `one\ntwo`;\n"), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two code lines, got %q", lines)
	}
	for _, line := range lines {
		if !strings.Contains(line, DarkTheme.String.On) {
			t.Errorf("string class lost on %q", line)
		}
	}
	// An unterminated single-line quote ends with its line, so the next line is
	// ordinary code again.
	got := codeOf(t, "go", "s := \"oops\nfunc f() {}\n")
	last := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if !strings.Contains(last[len(last)-1], DarkTheme.Keyword.On) {
		t.Errorf("a stray quote leaked past its line: %q", got)
	}
}

func TestHighlightFlushesAtBlockClose(t *testing.T) {
	// A fence left open at end of input still renders its last line.
	in := "```go\nfunc f() {\n"
	got := stripSGR(renderThemed(t, in, DarkTheme))
	if want := renderOf(t, in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !strings.Contains(got, "func f() {") {
		t.Errorf("the final line was dropped: %q", got)
	}
	// An empty block stays visible whether or not it is highlighted.
	wantRender(t, "```go\n```\n", "go\n"+emptyCodeMarker+"\n")
}

func TestHighlightInsideQuote(t *testing.T) {
	in := "> ```go\n> func f() {}\n> ```\n"
	wantRender(t, in, "│ go\n│ func f() {}\n")
	got := renderThemed(t, in, DarkTheme)
	if stripSGR(got) != renderOf(t, in) {
		t.Errorf("highlighting changed a quoted code block: %q", got)
	}
	assertInvariant(t, in)
}

func TestHighlightTokenClasses(t *testing.T) {
	styles := map[hlClass]Style{
		hlKeyword: DarkTheme.Keyword,
		hlString:  DarkTheme.String,
		hlComment: DarkTheme.Comment,
		hlPunct:   DarkTheme.Punct,
	}
	got := codeOf(t, "go", "return f(\"s\") // c\n")
	for class, st := range styles {
		if !strings.Contains(got, st.On) {
			t.Errorf("class %d is missing from %q", class, got)
		}
	}
	// Whitespace carries no token class of its own, so it renders in the block
	// style alone.
	if strings.Contains(codeOf(t, "go", "  \n"), DarkTheme.Keyword.On) {
		t.Error("whitespace was classified")
	}
}
