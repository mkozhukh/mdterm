package mdterm

import (
	"bytes"
	"strings"
	"testing"
)

// Stage 9: pipe tables (spec §8.10, §14).

// renderWidth renders an input against a terminal width.
func renderWidth(t *testing.T, input string, width int) string {
	t.Helper()
	var buf bytes.Buffer
	s := New(&buf, WithTheme(PlainTheme), WithWidth(width))
	if err := s.Render(input); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestTableEvents(t *testing.T) {
	wantEvents(t, "| a | b |\n| --- | ---: |\n| 1 | 2 |\n",
		"+table", "+thead", "+tr",
		"+th", `text("a")`, "-th",
		"+th(align=right)", `text("b")`, "-th",
		"-tr", "-thead",
		"+tbody", "+tr",
		"+td", `text("1")`, "-td",
		"+td(align=right)", `text("2")`, "-td",
		"-tr", "-tbody", "-table")

	// The body container opens only when a body row exists (spec §8.10).
	wantEvents(t, "| a |\n| - |\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "-tr", "-thead", "-table")

	// Missing cells are emitted empty through the declared count; extra cells
	// beyond it are ignored.
	wantEvents(t, "| a | b |\n|---|---|\n| 1 |\n| 1 | 2 | 3 |\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "+th", `text("b")`, "-th",
		"-tr", "-thead", "+tbody",
		"+tr", "+td", `text("1")`, "-td", "+td", "-td", "-tr",
		"+tr", "+td", `text("1")`, "-td", "+td", `text("2")`, "-td", "-tr",
		"-tbody", "-table")
}

func TestTableRecognition(t *testing.T) {
	// A delimiter row without a pipe is a Setext underline, not a table.
	wantEvents(t, "head\n---\n", "+heading(level=2)", `text("head")`, "-heading")
	// A mismatched column count leaves an ordinary paragraph.
	wantEvents(t, "| a | b |\n|---|\n",
		`text("| a | b |")`, "+para", `softbreak("")`, `text("|---|")`, "-para")
	// A paragraph with earlier committed lines cannot be retyped (spec §8.10).
	wantEvents(t, "text\n| a | b |\n|---|---|\n",
		`text("text")`, `softbreak("")`, `text("| a | b |")`,
		"+para", `softbreak("")`, `text("|---|---|")`, "-para")
	// Leading and trailing pipes are optional on both rows.
	wantEvents(t, "a | b\n--- | ---\n1 | 2\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "+th", `text("b")`, "-th",
		"-tr", "-thead", "+tbody", "+tr", "+td", `text("1")`, "-td",
		"+td", `text("2")`, "-td", "-tr", "-tbody", "-table")
	// Leaving table-row syntax closes the table before the new block.
	wantEvents(t, "| a |\n| - |\n| 1 |\n# head\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "-tr", "-thead",
		"+tbody", "+tr", "+td", `text("1")`, "-td", "-tr", "-tbody", "-table",
		"+heading(level=1)", `text("head")`, "-heading")
	// A blank line ends it too.
	wantEvents(t, "| a |\n| - |\n\nafter\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "-tr", "-thead", "-table",
		"+para", `text("after")`, "-para")
}

func TestTableCellBoundaries(t *testing.T) {
	// An escaped pipe and a pipe inside a resolved construct are content.
	wantEvents(t, "| a | b |\n|---|---|\n| x \\| y | `p\\|q` |\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "+th", `text("b")`, "-th",
		"-tr", "-thead", "+tbody", "+tr",
		"+td", `text("x ")`, `text("|")`, `text(" y")`, "-td",
		"+td", "+code", `codetext("p\\|q")`, "-code", "-td",
		"-tr", "-tbody", "-table")
	// Cell edges are trimmed and empty cells stay empty.
	wantEvents(t, "|a|b|\n|-|-|\n|   |  z  |\n",
		"+table", "+thead", "+tr", "+th", `text("a")`, "-th", "+th", `text("b")`, "-th",
		"-tr", "-thead", "+tbody", "+tr",
		"+td", "-td", "+td", `text("z")`, "-td", "-tr", "-tbody", "-table")
}

func TestTableGeometry(t *testing.T) {
	want := "┌───┬────┐\n" +
		"│ a │ bb │\n" +
		"├───┼────┤\n" +
		"│ 1 │ 22 │\n" +
		"└───┴────┘\n"
	wantRender(t, "| a | bb |\n|---|----|\n| 1 | 22 |\n", want)

	// Every line of a box is the same display width.
	for _, line := range strings.Split(strings.TrimSuffix(want, "\n"), "\n") {
		if w := displayWidth(line); w != 10 {
			t.Errorf("line %q is %d columns, want 10", line, w)
		}
	}
}

func TestTableAlignment(t *testing.T) {
	in := "| l | c | r |\n|:--|:-:|--:|\n| x | x | x |\n"
	got := renderOf(t, in)
	want := "┌───┬───┬───┐\n" +
		"│ l │ c │ r │\n" +
		"├───┼───┼───┤\n" +
		"│ x │ x │ x │\n" +
		"└───┴───┴───┘\n"
	if got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

func TestTableWidthLimiting(t *testing.T) {
	in := "| name | description |\n|---|---|\n| alpha | a fairly long description that wraps |\n"
	got := renderWidth(t, in, 30)
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		line = strings.TrimPrefix(line, "\x1b[3A\r\x1b[J")
		if w := displayWidth(line); w > 30 {
			t.Errorf("line %q is %d columns, over the limit", line, w)
		}
	}
	if !strings.Contains(got, "description that") {
		t.Errorf("content did not wrap:\n%s", got)
	}
	// A terminal too narrow for even minimal cells keeps natural widths rather
	// than producing invalid geometry (spec §14.3).
	narrow := renderWidth(t, in, 6)
	if !strings.Contains(narrow, "a fairly long description that wraps") {
		t.Errorf("narrow table should fall back to natural widths:\n%s", narrow)
	}
}

func TestTableUnicodeWidth(t *testing.T) {
	// Wide characters and emoji clusters are two columns, so the finished box
	// is six wide: two content columns, two of padding, two borders.
	got := renderOf(t, "| a |\n|---|\n| 日本 |\n| 🇯🇵 |\n")
	if i := strings.LastIndex(got, "\x1b[J"); i >= 0 {
		got = got[i+len("\x1b[J"):]
	}
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if w := displayWidth(line); w != 8 {
			t.Errorf("line %q is %d columns, want 8", line, w)
		}
	}
}

func TestTableRedrawsOnlyItself(t *testing.T) {
	got := renderOf(t, "before\n\n| n |\n|---|\n| 1 |\n| wider cell |\n\nafter\n")
	if !strings.HasPrefix(got, "before\n\n") {
		t.Errorf("content before the table was disturbed:\n%q", got)
	}
	if !strings.HasSuffix(got, "\nafter\n") {
		t.Errorf("content after the table was disturbed:\n%q", got)
	}
	// The rewind covers exactly the lines the table had drawn: top border,
	// header, separator, and one body row.
	if !strings.Contains(got, "\x1b[4A\r\x1b[J") {
		t.Errorf("expected a four-line rewind:\n%q", got)
	}
	if n := strings.Count(got, "\r\x1b[J"); n != 1 {
		t.Errorf("expected exactly one repaint, got %d:\n%q", n, got)
	}
	if !strings.Contains(got, "│ wider cell │") {
		t.Errorf("the widening row is missing:\n%q", got)
	}
}

func TestTableRepaintCap(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("| n |\n|---|\n")
	for i := 0; i < maxRepaints+10; i++ {
		sb.WriteString("| " + strings.Repeat("x", i+1) + " |\n")
	}
	got := renderOf(t, sb.String())
	if n := strings.Count(got, "\r\x1b[J"); n != maxRepaints {
		t.Errorf("got %d repaints, want the cap of %d", n, maxRepaints)
	}
	// Rows past the cap are still appended.
	if !strings.Contains(got, strings.Repeat("x", maxRepaints+10)) {
		t.Errorf("a row past the repaint cap was dropped")
	}
}

func TestTableStylesSurviveWrapping(t *testing.T) {
	in := "| a |\n|---|\n| **one two three four** |\n"
	got := renderThemed(t, in, DarkTheme)
	if stripSGR(got) != stripSGR(renderOf(t, in)) {
		t.Errorf("styling changed the visible table")
	}
	// A styled cell still ends its line with the terminal reset to normal, so
	// no attribute leaks past the table border.
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if i := strings.LastIndex(line, StyleBold); i >= 0 {
			if !strings.Contains(line[i:], ColorReset) {
				t.Errorf("bold is left open on line %q", line)
			}
		}
	}

	// A hyperlink that wraps stays syntactically valid in every slice.
	link := "| a |\n|---|\n| [one two three four five](https://example.com) |\n"
	out := renderWidth(t, link, 16)
	for _, line := range strings.Split(out, "\n") {
		// osc8Close begins with osc8Prefix, so an opener is a prefix that is
		// not part of a closer.
		closes := strings.Count(line, osc8Close)
		if opens := strings.Count(line, osc8Prefix) - closes; opens != closes {
			t.Errorf("unbalanced hyperlink on line %q", line)
		}
	}
}

func TestTableInQuote(t *testing.T) {
	want := "│ ┌───┬───┐\n" +
		"│ │ a │ b │\n" +
		"│ ├───┼───┤\n" +
		"│ │ 1 │ 2 │\n" +
		"│ └───┴───┘\n"
	wantRender(t, "> | a | b |\n> |---|---|\n> | 1 | 2 |\n", want)
}

func TestTableSpacing(t *testing.T) {
	got := renderOf(t, "text\n\n| a |\n|---|\n\ntail\n")
	want := "text\n\n┌───┐\n│ a │\n├───┤\n└───┘\n\ntail\n"
	if got != want {
		t.Errorf("got:\n%qwant:\n%q", got, want)
	}
}

func TestTableChunkInvariance(t *testing.T) {
	for _, in := range []string{
		"| a | b |\n|---|---:|\n| 1 | 2 |\n| longer | x |\n",
		"> | a |\n> |---|\n> | 1 |\n",
		"- | a |\n  |---|\n  | 1 |\n",
		"| a | b |\n|---|---|\n| `x\\|y` | **z** |\n\nafter\n",
		"text\n| a |\n|---|\n",
		"| 日本 | 🇯🇵 |\n|---|---|\n| x | y |\n",
	} {
		assertInvariant(t, in)
	}
}

// --- display width and wrapping --------------------------------------------

func TestDisplayWidth(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"日本語", 6},
		{"é", 1},                   // combining acute
		{"\U0001F1EF\U0001F1F5", 2}, // regional indicator pair
		{"1️⃣", 2},                  // keycap
		{"\U0001F469‍\U0001F469‍\U0001F466", 2},      // ZWJ family
		{"\U0001F44D\U0001F3FD", 2},                  // skin tone modifier
		{ColorReset + "ab" + StyleBold, 2},           // SGR is invisible
		{osc8Open("http://x") + "ab" + osc8Close, 2}, // so is OSC 8
		{"a\nbbb", 3},   // widest line
		{"\xff\xfe", 2}, // malformed bytes
	}
	for _, c := range cases {
		if got := displayWidth(c.in); got != c.want {
			t.Errorf("displayWidth(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestMinRunWidth(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"one two", 3},
		{"unbreakable", 11},
		{"a/b/c", 2},    // path punctuation offers breaks
		{"日本語", 2},      // adjacent wide characters may be split
		{"one\ntwo", 3}, // a forced newline resets the run
	}
	for _, c := range cases {
		if got := minRunWidth(c.in); got != c.want {
			t.Errorf("minRunWidth(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestWrapCell(t *testing.T) {
	got := wrapCell("one two three", 7)
	want := []string{"one two", "three"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("wrapCell = %q, want %q", got, want)
	}
	// A cluster is never split, even when it does not fit.
	if got := wrapCell("日本", 1); len(got) != 2 || got[0] != "日" {
		t.Errorf("wrapCell of wide characters = %q", got)
	}
	// An empty cell still contributes one slice.
	if got := wrapCell("", 5); len(got) != 1 || got[0] != "" {
		t.Errorf("wrapCell(\"\") = %q", got)
	}
	// A forced newline starts a new slice.
	if got := wrapCell("a\nb", 10); len(got) != 2 {
		t.Errorf("wrapCell across a newline = %q", got)
	}
	// Continuation slices reopen the styles they inherit and close them again.
	slices := wrapCell(StyleBold+"one two"+ColorReset, 3)
	for _, s := range slices {
		if !strings.HasPrefix(s, StyleBold) || !strings.HasSuffix(s, ColorReset) {
			t.Errorf("slice %q is not self-contained", s)
		}
	}
}

func TestPadSlice(t *testing.T) {
	if got := padSlice("ab", 6, alignLeft); got != "ab    " {
		t.Errorf("left = %q", got)
	}
	if got := padSlice("ab", 6, alignRight); got != "    ab" {
		t.Errorf("right = %q", got)
	}
	// An odd remainder goes to the right (spec §14.4).
	if got := padSlice("ab", 5, alignCenter); got != " ab  " {
		t.Errorf("center = %q", got)
	}
}
