package mdterm

import (
	"strings"
	"testing"
)

// wantEvents checks the event log of an input against an expected sequence and
// then checks that the same events come out under every chunking.
func wantEvents(t *testing.T, input string, want ...string) {
	t.Helper()
	if got := eventsOf(t, input); !equalLogs(got, wrap(want)) {
		t.Errorf("input %q\n got: %s\nwant: %s", input, strings.Join(got, " "), strings.Join(wrap(want), " "))
	}
	assertInvariant(t, input)
}

// wrap adds the enclosing document events every stream carries.
func wrap(want []string) []string {
	out := make([]string, 0, len(want)+2)
	out = append(out, "+document")
	out = append(out, want...)
	return append(out, "-document")
}

func TestATXHeadings(t *testing.T) {
	wantEvents(t, "# Title\n", `+heading(level=1)`, `text("Title")`, "-heading")
	wantEvents(t, "###### Six\n", `+heading(level=6)`, `text("Six")`, "-heading")
	wantEvents(t, "## Closed ##\n", `+heading(level=2)`, `text("Closed")`, "-heading")
	wantEvents(t, "## Hash # inside\n", `+heading(level=2)`, `text("Hash # inside")`, "-heading")
	wantEvents(t, "#\n", `+heading(level=1)`, "-heading")
	wantEvents(t, "###\n", `+heading(level=3)`, "-heading")
	wantEvents(t, "   # Indented\n", `+heading(level=1)`, `text("Indented")`, "-heading")

	// Seven hashes, a missing space, and four spaces of indent are not headings.
	wantEvents(t, "####### Seven\n", "+para", `text("####### Seven")`, "-para")
	wantEvents(t, "#NoSpace\n", "+para", `text("#NoSpace")`, "-para")
}

func TestThematicBreaks(t *testing.T) {
	for _, in := range []string{"***\n", "---\n", "___\n", " - - -\n", "*****\n", "_ _ _ _\n"} {
		wantEvents(t, in, "+hr", "-hr")
	}
	// A short run is not a break; a paragraph then sees it as a Setext underline.
	wantEvents(t, "--\n", "+para", `text("--")`, "-para")
	// Mismatched markers are not a break, and resolve as ordinary emphasis.
	wantEvents(t, "*-*\n", "+para", "+em", `text("-")`, "-em", "-para")
}

func TestParagraphs(t *testing.T) {
	wantEvents(t, "one\n", "+para", `text("one")`, "-para")
	// The safe prefix streams before the paragraph enter event (spec §8.4).
	wantEvents(t, "one\ntwo\n", `text("one")`, "+para", `softbreak("")`, `text("two")`, "-para")
	wantEvents(t, "one\n\ntwo\n",
		"+para", `text("one")`, "-para",
		"+para", `text("two")`, "-para")
	// Leading whitespace on a continuation line is not content.
	wantEvents(t, "one\n    two\n", `text("one")`, "+para", `softbreak("")`, `text("two")`, "-para")
	// Blank lines around and between blocks produce no stray events.
	wantEvents(t, "\n\n\nalone\n\n\n", "+para", `text("alone")`, "-para")
}

func TestParagraphInterruption(t *testing.T) {
	wantEvents(t, "text\n# Heading\n",
		"+para", `text("text")`, "-para",
		`+heading(level=1)`, `text("Heading")`, "-heading")
	wantEvents(t, "text\n***\n",
		"+para", `text("text")`, "-para",
		"+hr", "-hr")
	wantEvents(t, "text\n```\ncode\n```\n",
		"+para", `text("text")`, "-para",
		"+code(fence=`)", `codetext("code\n")`, "-code")
	// Indented code cannot interrupt a paragraph.
	wantEvents(t, "text\n    still text\n",
		`text("text")`, "+para", `softbreak("")`, `text("still text")`, "-para")
}

func TestFencedCode(t *testing.T) {
	wantEvents(t, "```\nplain\n```\n",
		"+code(fence=`)", `codetext("plain\n")`, "-code")
	wantEvents(t, "```go\nx := 1\n```\n",
		"+code(fence=`,info=go,lang=go)", `codetext("x := 1\n")`, "-code")
	wantEvents(t, "~~~ go extra args\ncode\n~~~\n",
		"+code(fence=~,info=go extra args,lang=go)", `codetext("code\n")`, "-code")
	// An empty fenced block still opens and closes.
	wantEvents(t, "```\n```\n", "+code(fence=`)", "-code")
	// Blank lines inside are content; the block ends at end of input if unclosed.
	wantEvents(t, "```\na\n\nb\n",
		"+code(fence=`)", `codetext("a\n")`, `codetext("\n")`, `codetext("b\n")`, "-code")
	// A shorter run, a different character, and indented text do not close it.
	wantEvents(t, "````\n```\n~~~\n````\n",
		"+code(fence=`)", "codetext(\"```\\n\")", `codetext("~~~\n")`, "-code")
	// Markdown inside a fence stays verbatim.
	wantEvents(t, "```\n# not a heading\n```\n",
		"+code(fence=`)", `codetext("# not a heading\n")`, "-code")
	// The opening fence's indentation is removed from content lines.
	wantEvents(t, "  ```\n    indented\n  ```\n",
		"+code(fence=`)", `codetext("  indented\n")`, "-code")
}

func TestIndentedCode(t *testing.T) {
	wantEvents(t, "    code\n", "+code", `codetext("code\n")`, "-code")
	wantEvents(t, "\tcode\n", "+code", `codetext("code\n")`, "-code")
	wantEvents(t, "      six\n", "+code", `codetext("  six\n")`, "-code")
	// Interior blank lines are preserved, trailing ones are dropped (spec §8.8).
	wantEvents(t, "    a\n\n    b\n",
		"+code", `codetext("a\n")`, `codetext("\n")`, `codetext("b\n")`, "-code")
	wantEvents(t, "    a\n\n\n",
		"+code", `codetext("a\n")`, "-code")
	// A non-indented line ends the block.
	wantEvents(t, "    a\ntext\n",
		"+code", `codetext("a\n")`, "-code",
		"+para", `text("text")`, "-para")
}

func TestBlockSequence(t *testing.T) {
	input := "# Title\n\nSome prose\nover two lines.\n\n---\n\n```js\nlet x = 1;\n```\n\n    indented\n\nlast\n"
	wantEvents(t, input,
		`+heading(level=1)`, `text("Title")`, "-heading",
		`text("Some prose")`, "+para", `softbreak("")`, `text("over two lines.")`, "-para",
		"+hr", "-hr",
		"+code(fence=`,info=js,lang=js)", `codetext("let x = 1;\n")`, "-code",
		"+code", `codetext("indented\n")`, "-code",
		"+para", `text("last")`, "-para")
}

// Code and HTML lines are final as soon as the line is (spec §17): a fenced
// block emits each line without waiting for the closing fence.
func TestCodeStreamsByLine(t *testing.T) {
	var sink sinkRecorder
	s := New(&sink, WithTheme(PlainTheme))
	if _, err := s.Write([]byte("```\nfirst\n")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); !strings.Contains(got, "first\n") {
		t.Errorf("code line was withheld: %q", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestUnclosedBlocksCloseAtEndOfInput(t *testing.T) {
	wantEvents(t, "```go\nx\n", "+code(fence=`,info=go,lang=go)", `codetext("x\n")`, "-code")
	wantEvents(t, "para without ending", "+para", `text("para without ending")`, "-para")
	wantEvents(t, "    code without ending", "+code", `codetext("code without ending\n")`, "-code")
}
