package mdterm

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
)

// Defensive checks over generated markup (spec §18).
//
// Random markup must not panic, hang, or unbalance the event stream.
func TestRandomMarkupIsSafe(t *testing.T) {
	alphabet := []string{
		"> ", ">", "- ", "* ", "1. ", "[", "]", "(", ")", ":", "^", "!", "<", ">",
		"<b>", "</b>", "<!--", "-->", "<div>", "`", "```", "~~", "==", "*", "_",
		"\n", "\n\n", " ", "\t", "a", "x", "[!NOTE]", "[ ] ", "[x] ", "&amp;",
		"---", "#", "&", "\x00", "\xff\xfe", "|", "\\", "|---|", "| a |",
		"```go", "```", "\xe4\xb8", "\U0001F1EF",
	}
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 4000; i++ {
		var sb strings.Builder
		for j := 0; j < 1+rng.Intn(24); j++ {
			sb.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		in := sb.String()
		r := &recorder{t: t}
		s := newTap(r)
		if _, err := s.Write([]byte(in)); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if len(r.blocks) != 0 || len(r.spans) != 0 {
			t.Fatalf("%q left %d blocks and %d spans open", in, len(r.blocks), len(r.spans))
		}
		var buf bytes.Buffer
		s2 := New(&buf, WithTheme(DarkTheme))
		if err := s2.Render(in); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
	}
}

// The same random inputs must render identically however they are chunked.
func TestRandomMarkupIsChunkInvariant(t *testing.T) {
	alphabet := []string{
		"> ", "- ", "1. ", "[a]: /u\n", "[^n]: b\n", "<b>", "</b>", "<!-- c -->",
		"\n", "\n\n", "text ", "`c`", "*e*", "[l](u)", "[r][d]", "[^f]", "==h==",
		"| a | b |\n", "|---|---|\n", "```js\n", "```\n", "x /* y\n",
	}
	rng := rand.New(rand.NewSource(11))
	for i := 0; i < 400; i++ {
		var sb strings.Builder
		for j := 0; j < 1+rng.Intn(12); j++ {
			sb.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		assertInvariant(t, sb.String())
	}
}

// Invalid UTF-8 must pass through unchanged and must not stall the walk
// (spec §18.3).
func TestInvalidUTF8(t *testing.T) {
	for _, in := range []string{
		"\xff\xfe bad bytes\n",
		"| \xff | b |\n|---|---|\n| \xc3 | 2 |\n",
		"```go\nx := \"\xe4\xb8\"\n```\n",
		"# \xed\xa0\x80\n",
	} {
		got := renderOf(t, in)
		if got == "" {
			t.Errorf("%q rendered nothing", in)
		}
		assertInvariant(t, in)
	}
	// A malformed byte is one column wide for measurement purposes.
	if w := displayWidth("\xff"); w != 1 {
		t.Errorf("a malformed byte measured %d columns, want 1", w)
	}
}

// Deeply nested input must neither crash nor loop; the depth caps of spec §18.2
// keep the stacks balanced.
func TestDeepNesting(t *testing.T) {
	for _, unit := range []string{"> ", "- ", "*", "`"} {
		in := strings.Repeat(unit, 500) + "x\n"
		r := &recorder{t: t}
		s := newTap(r)
		if err := s.Render(in); err != nil {
			t.Fatalf("%q: %v", unit, err)
		}
		if len(r.blocks) != 0 || len(r.spans) != 0 {
			t.Fatalf("%q left %d blocks and %d spans open", unit, len(r.blocks), len(r.spans))
		}
		var buf bytes.Buffer
		if err := New(&buf, WithTheme(DarkTheme), WithWidth(80)).Render(in); err != nil {
			t.Fatalf("%q: %v", unit, err)
		}
	}
}
