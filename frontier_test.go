package mdterm

import (
	"strings"
	"testing"
)

// Stage 3: the paragraph commit frontier (spec §8.3–8.5).

// A one-line Setext heading is never first shown as a paragraph (spec §19.1).
func TestSetextSingleLine(t *testing.T) {
	wantEvents(t, "Title\n===\n", `+heading(level=1)`, `text("Title")`, "-heading")
	wantEvents(t, "Title\n---\n", `+heading(level=2)`, `text("Title")`, "-heading")
	wantEvents(t, "Title\n=\n", `+heading(level=1)`, `text("Title")`, "-heading")
	wantEvents(t, "Title\n---   \n", `+heading(level=2)`, `text("Title")`, "-heading")
	wantRender(t, "Title\n===\n", "Title\n")
	wantRender(t, "Sub\n---\n", "## Sub\n")
}

// Nothing of a Setext candidate reaches the sink before its underline arrives.
func TestSetextWithholdsOutput(t *testing.T) {
	var sink sinkRecorder
	s := New(&sink, WithTheme(PlainTheme))
	if _, err := s.Write([]byte("Title\n")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != "" {
		t.Errorf("paragraph text escaped before the underline: %q", got)
	}
	if _, err := s.Write([]byte("===\n")); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != "Title\n" {
		t.Errorf("got %q", got)
	}
}

// Only the final held line becomes the heading; earlier lines were already
// committed as paragraph content (spec §8.5, §16).
func TestSetextMultilineCompromise(t *testing.T) {
	wantEvents(t, "one\ntwo\n===\n",
		`text("one")`, "+para", "-para",
		`+heading(level=1)`, `text("two")`, "-heading")
	wantRender(t, "one\ntwo\n===\n", "one\n\ntwo\n")
}

// A Setext underline outranks a thematic break, but only with a paragraph open.
func TestSetextVersusThematicBreak(t *testing.T) {
	wantEvents(t, "text\n---\n", `+heading(level=2)`, `text("text")`, "-heading")
	wantEvents(t, "---\n", "+hr", "-hr")
	wantEvents(t, "text\n\n---\n",
		"+para", `text("text")`, "-para", "+hr", "-hr")
	// Stars are never an underline.
	wantEvents(t, "text\n***\n", "+para", `text("text")`, "-para", "+hr", "-hr")
	// An underline needs an open paragraph, not a closed leaf.
	wantEvents(t, "# H\n===\n", `+heading(level=1)`, `text("H")`, "-heading",
		"+para", `text("===")`, "-para")
}

// The safe prefix is emitted once and never repeated as the window slides.
func TestCommittedTextIsNotRepeated(t *testing.T) {
	input := "alpha\nbravo\ncharlie\ndelta\n"
	wantEvents(t, input,
		`text("alpha")`, `softbreak("")`, `text("bravo")`, `softbreak("")`, `text("charlie")`,
		"+para", `softbreak("")`, `text("delta")`, "-para")
	wantRender(t, input, "alpha\nbravo\ncharlie\ndelta\n")
}

// The held window stays one line wide for ordinary prose, so a long document
// does not accumulate (spec §17).
func TestFrontierBoundsRetainedInput(t *testing.T) {
	p := newParser(&recorder{t: t})
	if err := p.begin(); err != nil {
		t.Fatal(err)
	}
	line := []byte(strings.Repeat("word ", 20))
	for i := 0; i < 500; i++ {
		if err := p.line(line); err != nil {
			t.Fatal(err)
		}
		if len(p.para) > 2*len(line)+2 {
			t.Fatalf("held window grew to %d bytes after %d lines", len(p.para), i+1)
		}
	}
	if err := p.finish(); err != nil {
		t.Fatal(err)
	}
}

// An unresolved opener pulls the frontier back to itself and holds until it is
// paired or the paragraph ends (spec §8.3, §9.4).
func TestFrontierHoldsUnresolvedOpeners(t *testing.T) {
	held := func(t *testing.T, input string, want int) {
		t.Helper()
		p := newParser(&recorder{t: t})
		if err := p.begin(); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSuffix(input, "\n"), "\n") {
			if err := p.line([]byte(line)); err != nil {
				t.Fatal(err)
			}
		}
		if len(p.para) != want {
			t.Errorf("input %q held %d bytes (%q), want %d", input, len(p.para), p.para, want)
		}
	}
	// Only the last line is held when nothing is open.
	held(t, "one\ntwo\n", len("\ntwo"))
	// An unmatched backtick run pulls the window back to the run.
	held(t, "a `b\nc\n", len("`b\nc"))
	// So does an unmatched emphasis opener and an unclosed bracket.
	held(t, "a *b\nc\n", len("*b\nc"))
	held(t, "a [b\nc\n", len("[b\nc"))
	// A resolved construct releases the window again.
	held(t, "a `b` c\nd\n", len("\nd"))
}
