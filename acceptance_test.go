package mdterm

import (
	"bytes"
	"strings"
	"testing"
)

// Stage 11: the acceptance list of spec §19, run as one suite. Each subtest is
// named for the criterion it covers; the detailed behaviour of each feature is
// exercised by the stage tests next to its implementation.

// partial renders an input without closing the session, which is what the
// latency criteria are about: what a reader can already see mid-stream.
func partial(t *testing.T, input string) string {
	t.Helper()
	var buf bytes.Buffer
	s := New(&buf, WithTheme(PlainTheme))
	if _, err := s.Write([]byte(input)); err != nil {
		t.Fatalf("write: %v", err)
	}
	return buf.String()
}

func TestAcceptanceParser(t *testing.T) {
	t.Run("commonmark leaves", func(t *testing.T) {
		wantEvents(t, "# h\n", "+heading(level=1)", `text("h")`, "-heading")
		wantEvents(t, "***\n", "+hr", "-hr")
		wantEvents(t, "    code\n", "+code", `codetext("code\n")`, "-code")
		wantEvents(t, "> q\n", "+quote", "+para", `text("q")`, "-para", "-quote")
		wantEvents(t, "- i\n", "+ul(marker=-)", "+item", "+para", `text("i")`, "-para", "-item", "-ul")
	})

	t.Run("extensions", func(t *testing.T) {
		// Tables, strikethrough, task lists, permissive autolinks, footnotes,
		// admonitions, and highlights (spec §3.1).
		for _, in := range []string{
			"| a |\n|---|\n| 1 |\n",
			"~~gone~~\n",
			"- [x] done\n",
			"see www.example.com now\n",
			"a[^n]\n\n[^n]: note\n",
			"> [!WARNING]\n> mind\n",
			"==hot==\n",
		} {
			assertInvariant(t, in)
		}
		if !strings.Contains(strings.Join(eventsOf(t, "| a |\n|---|\n"), " "), "+table") {
			t.Error("tables are not recognised")
		}
		if !strings.Contains(strings.Join(eventsOf(t, "~~x~~\n"), " "), "+strike") {
			t.Error("strikethrough is not recognised")
		}
		if !strings.Contains(strings.Join(eventsOf(t, "==x==\n"), " "), "+mark") {
			t.Error("highlights are not recognised")
		}
		if !strings.Contains(strings.Join(eventsOf(t, "- [x] d\n"), " "), "task=x") {
			t.Error("task items are not recognised")
		}
		if !strings.Contains(strings.Join(eventsOf(t, "a[^n]\n"), " "), "+fnref") {
			t.Error("footnote references are not recognised")
		}
		if !strings.Contains(strings.Join(eventsOf(t, "> [!TIP]\n> x\n"), " "), "admon=tip") {
			t.Error("admonitions are not recognised")
		}
	})

	t.Run("chunk invariance", func(t *testing.T) {
		assertInvariant(t, "# h\n\npara *one* two\n\n| a | b |\n|--:|---|\n| 1 | 2 |\n\n```go\nx := 1\n```\n")
	})

	t.Run("empty input", func(t *testing.T) {
		if got := eventsOf(t, ""); !equalLogs(got, []string{"+document", "-document"}) {
			t.Errorf("empty input produced %v", got)
		}
		if got := renderOf(t, ""); got != "" {
			t.Errorf("empty input rendered %q", got)
		}
	})

	t.Run("trailing unterminated line", func(t *testing.T) {
		wantRender(t, "no newline", "no newline\n")
	})

	t.Run("split CRLF", func(t *testing.T) {
		var buf bytes.Buffer
		s := New(&buf, WithTheme(PlainTheme))
		s.Write([]byte("a\r"))
		s.Write([]byte("\nb\n"))
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if got := buf.String(); got != "a\nb\n" {
			t.Errorf("split CRLF rendered %q", got)
		}
	})

	t.Run("paragraph streams early", func(t *testing.T) {
		// The safe prefix is visible before the paragraph closes, and closing
		// does not repeat it.
		early := partial(t, "alpha\nbravo\ncharlie\n")
		if !strings.HasPrefix(early, "alpha\n") {
			t.Errorf("nothing streamed before close: %q", early)
		}
		full := renderOf(t, "alpha\nbravo\ncharlie\n")
		if full != "alpha\nbravo\ncharlie\n" {
			t.Errorf("paragraph text was duplicated or lost: %q", full)
		}
	})

	t.Run("cross-line constructs", func(t *testing.T) {
		wantRender(t, "*one\ntwo* three\n", "one\ntwo three\n")
		wantRender(t, "`one\ntwo` three\n", "one two three\n")
		if got := stripOSC(renderOf(t, "[one\ntwo](/u)\n")); got != "one\ntwo\n" {
			t.Errorf("a link across a line ending leaked: %q", got)
		}
		assertInvariant(t, "[one\ntwo](/u)\n")
	})

	t.Run("unclosed code span", func(t *testing.T) {
		// Held until the paragraph closes, then literal (spec §9.4).
		if got := partial(t, "a `b\n"); got != "" {
			t.Errorf("an open code span was committed early: %q", got)
		}
		wantRender(t, "a `b\n", "a `b\n")
	})

	t.Run("single-line setext", func(t *testing.T) {
		if got := partial(t, "Title\n"); got != "" {
			t.Errorf("the heading line was shown as a paragraph first: %q", got)
		}
		wantRender(t, "Title\n===\n", "Title\n")
	})

	t.Run("verbatim blocks stream by line", func(t *testing.T) {
		if got := partial(t, "```\none\ntwo\n"); got != "one\ntwo\n" {
			t.Errorf("fenced code did not stream by line: %q", got)
		}
		if got := partial(t, "<div>\nbody\n"); !strings.Contains(got, "body") {
			t.Errorf("HTML did not stream by line: %q", got)
		}
	})

	t.Run("indented code blanks", func(t *testing.T) {
		wantRender(t, "    a\n\n    b\n\n\n", "a\n\nb\n")
	})

	t.Run("table after reclamation", func(t *testing.T) {
		// A long paragraph forces the input buffer to be reclaimed before the
		// table is reached (spec §6.3).
		var sb strings.Builder
		for i := 0; i < 400; i++ {
			sb.WriteString("filler line of ordinary prose\n")
		}
		sb.WriteString("\n| a | b |\n|---|---|\n| 1 | 2 |\n\ntail\n")
		got := renderOf(t, sb.String())
		if !strings.Contains(got, "│ 1 │ 2 │") || !strings.HasSuffix(got, "\ntail\n") {
			t.Errorf("the table or its successor was damaged: %q", got[len(got)-120:])
		}
	})

	t.Run("first definition wins", func(t *testing.T) {
		got := renderOf(t, "[A]: /first\n[a]: /second\n\ntext\n")
		if !strings.Contains(got, "/first") || strings.Contains(got, "/second") {
			t.Errorf("duplicate definitions did not keep the first: %q", got)
		}
	})
}

func TestAcceptanceStreaming(t *testing.T) {
	t.Run("reference hints", func(t *testing.T) {
		wantRender(t, "[label][ref]\n", "label ref:[ref]\n")
		wantRender(t, "![alt][ref]\n", "[IMG: alt (ref:[ref])]\n")
	})

	t.Run("inline links are not hints", func(t *testing.T) {
		out := renderOf(t, "[label](/u)\n")
		if strings.Contains(out, "ref:[") {
			t.Errorf("an inline link became a hint: %q", out)
		}
	})

	t.Run("references section", func(t *testing.T) {
		got := renderOf(t, "text\n\n[b]: /two\n[a]: /one\n")
		i, j := strings.Index(got, "/two"), strings.Index(got, "/one")
		if i < 0 || j < 0 || i > j {
			t.Errorf("definitions are not in definition order: %q", got)
		}
		if !strings.Contains(got, "References") {
			t.Errorf("no References section: %q", got)
		}
	})

	t.Run("orphan footnote reference", func(t *testing.T) {
		// The reference renders as its raw label, whether or not a definition
		// ever arrives (spec §13.5).
		wantRender(t, "see[^gone]\n", "see[gone]\n")
	})

	t.Run("unreferenced footnote definition", func(t *testing.T) {
		got := renderOf(t, "text\n\n[^n]: never used\n")
		if !strings.Contains(got, "Footnotes") || !strings.Contains(got, "never used") {
			t.Errorf("an unreferenced definition was dropped: %q", got)
		}
	})

	t.Run("late loose evidence", func(t *testing.T) {
		// The first item is already on screen when the blank line proves the
		// list loose, so the separation is added rather than retrofitted.
		wantRender(t, "- a\n\n- b\n", "• a\n\n• b\n")
	})

	t.Run("multiline setext", func(t *testing.T) {
		// Only the final held line becomes the heading (spec §16).
		wantRender(t, "one\ntwo\n===\n", "one\n\ntwo\n")
	})
}

func TestAcceptanceRenderer(t *testing.T) {
	t.Run("nested styles survive resets", func(t *testing.T) {
		got := renderThemed(t, "**bold *and italic* still bold**\n", DarkTheme)
		// After the inner emphasis resets everything, bold must come back
		// before the text that is still inside it.
		tail := got[strings.Index(got, ColorReset):strings.Index(got, "still")]
		if !strings.Contains(tail, StyleBold) {
			t.Errorf("bold was not reinstated after the inner reset: %q", got)
		}
		if stripSGR(got) != renderOf(t, "**bold *and italic* still bold**\n") {
			t.Errorf("styling changed the visible text")
		}
	})

	t.Run("separator flushes before early content", func(t *testing.T) {
		// Streamed paragraph text and an early span opener both flush the
		// armed blank line (spec §11.4).
		wantRender(t, "a\n\nb\nc\n", "a\n\nb\nc\n")
		wantRender(t, "a\n\n*b*\nc\n", "a\n\nb\nc\n")
	})

	t.Run("prefix on every line", func(t *testing.T) {
		wantRender(t, ">> a\n>> \n>> b\n", "│ │ a\n│ │ \n│ │ b\n")
		wantRender(t, "> ```\n> x\n> ```\n", "│ x\n")
		wantRender(t, "> <div>\n> raw\n> </div>\n", "│ <div>\n│ raw\n│ </div>\n")
		// The admonition's type label sits above its bar (spec §12.5).
		wantRender(t, "> [!NOTE]\n> a\n> b\n", "[note]\n│ a\n│ b\n")
	})

	t.Run("osc 8 hyperlinks", func(t *testing.T) {
		got := renderOf(t, "[l](https://e.com/a b)\n")
		if !strings.Contains(got, osc8Prefix) || !strings.Contains(got, osc8Close) {
			t.Errorf("no hyperlink: %q", got)
		}
		if strings.Contains(got, "e.com/a b") {
			t.Errorf("the destination was not sanitized: %q", got)
		}
		// Disabling OSC 8 exposes the destination instead.
		var buf bytes.Buffer
		s := New(&buf, WithTheme(PlainTheme), WithHyperlinks(false))
		if err := s.Render("[l](/u)\n"); err != nil {
			t.Fatal(err)
		}
		if got := buf.String(); got != "l (/u)\n" {
			t.Errorf("without OSC 8 got %q", got)
		}
	})

	t.Run("entities", func(t *testing.T) {
		wantRender(t, "&amp; &nope; &#65;\n", "& &nope; A\n")
	})

	t.Run("html comments stay hidden", func(t *testing.T) {
		var buf bytes.Buffer
		s := New(&buf, WithTheme(PlainTheme))
		// The terminator is split across writes (spec §12.8).
		s.Write([]byte("<!-- secret --"))
		s.Write([]byte(">\nafter\n"))
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if got := buf.String(); strings.Contains(got, "secret") {
			t.Errorf("comment content leaked: %q", got)
		}
	})

	t.Run("highlighting", func(t *testing.T) {
		in := "```go\nfunc f() {} // c\n```\n"
		if got, want := stripSGR(renderThemed(t, in, DarkTheme)), renderOf(t, in); got != want {
			t.Errorf("highlighting changed the code: %q", got)
		}
		if !strings.Contains(renderThemed(t, in, DarkTheme), DarkTheme.Keyword.On) {
			t.Error("a supported language was not highlighted")
		}
		plain := "```nosuchlang\nfunc f() {}\n```\n"
		out := renderThemed(t, plain, DarkTheme)
		if strings.Contains(out[strings.IndexByte(out, '\n'):], DarkTheme.Keyword.On) {
			t.Error("an unsupported language was highlighted")
		}
	})

	t.Run("empty code block", func(t *testing.T) {
		wantRender(t, "```\n```\n", emptyCodeMarker+"\n")
	})

	t.Run("tables", func(t *testing.T) {
		got := renderWidth(t, "| a | bbbb |\n|:--|--:|\n| **x** | 日本 |\n", 40)
		if i := strings.LastIndex(got, "\x1b[J"); i >= 0 {
			got = got[i+3:] // the table as it finally stands
		}
		// Left alignment pads on the right, right alignment on the left, and a
		// wide character counts as two columns.
		if !strings.Contains(got, "│ x │ 日本 │") {
			t.Errorf("alignment or width is wrong: %q", got)
		}
		lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
		for _, line := range lines {
			if w, want := displayWidth(line), displayWidth(lines[0]); w != want {
				t.Errorf("line %q is %d columns, want %d", line, w, want)
			}
		}
	})

	t.Run("table redraw is local", func(t *testing.T) {
		got := renderOf(t, "head\n\n| n |\n|---|\n| 1 |\n| much wider |\n\ntail\n")
		if !strings.HasPrefix(got, "head\n\n") || !strings.HasSuffix(got, "\ntail\n") {
			t.Errorf("a repaint disturbed content outside the table: %q", got)
		}
	})

	t.Run("final partial line is delivered", func(t *testing.T) {
		// The output spool holds an unfinished line; close must deliver it.
		wantRender(t, "tail with no newline", "tail with no newline\n")
	})
}
