package mdterm

import (
	"strings"
	"testing"
)

// wantPlain checks output rendered without colour and without OSC 8, which is
// where the deferred sections are easiest to read.
func wantPlain(t *testing.T, input, want string) {
	t.Helper()
	var buf strings.Builder
	s := New(&buf, WithTheme(PlainTheme), WithHyperlinks(false))
	if err := s.Render(input); err != nil {
		t.Fatal(err)
	}
	if buf.String() != want {
		t.Errorf("input %q\n got: %q\nwant: %q", input, buf.String(), want)
	}
	assertInvariant(t, input)
}

// Definitions do not render at their source position; they come back at end of
// input in definition order (spec §8.11, §10, §12.9).
func TestLinkDefinitionsAreDeferred(t *testing.T) {
	wantEvents(t, "[a]: /one\n[b]: /two\n\ntext\n",
		"+para", `text("text")`, "-para",
		"+references", `text("[a]: /one\n")`, `text("[b]: /two\n")`, "-references")
	wantPlain(t, "[a]: /one\n\ntext\n", "text\n\nReferences\n[a]: /one\n")
	// A block that only looks like a definition stays paragraph text.
	wantRender(t, "[not a def] is text\n", "not a def ref:[not a def] is text\n")
	// The section appears only when something was retained.
	wantRender(t, "plain\n", "plain\n")
}

// Definition syntax may continue on the following lines (spec §8.11).
func TestLinkDefinitionForms(t *testing.T) {
	wantPlain(t, "[a]: /url \"Title\"\n\nx\n", "x\n\nReferences\n[a]: /url \"Title\"\n")
	wantPlain(t, "[a]:\n  /url\n  \"t\"\n\nx\n", "x\n\nReferences\n[a]: /url \"t\"\n")
	wantPlain(t, "[a]: <sp ace>\n\nx\n", "x\n\nReferences\n[a]: <sp ace>\n")
}

// The first definition for a normalized label wins (spec §8.11, §19.1).
func TestDuplicateDefinitions(t *testing.T) {
	wantPlain(t, "[dup]: /one\n[DUP]: /two\n", "References\n[dup]: /one\n")
	wantRender(t, "[^n]: first\n[^n]: second\n", "Footnotes\n[n] first\n")
}

// Every syntactic reference renders immediately, definition or not, and never
// becomes clickable afterwards (spec §9.7, §16).
func TestFootnoteReferences(t *testing.T) {
	wantEvents(t, "a[^1]b\n",
		"+para", `text("a")`, "+fnref(label=1)", "-fnref", `text("b")`, "-para")
	wantRender(t, "Orphan[^gone].\n", "Orphan[gone].\n")
	wantRender(t, "Note[^1] here.\n\n[^1]: The note.\n",
		"Note[1] here.\n\nFootnotes\n[1] The note.\n")
	// The same label may be referenced repeatedly.
	wantRender(t, "[^1] and [^1]\n", "[1] and [1]\n")
	// A label with a space is not a reference.
	wantRender(t, "no [^a b] ref\n", "no ^a b ref:[^a b] ref\n")
}

// Unreferenced definitions still render, in definition order (spec §9.7).
func TestFootnoteSection(t *testing.T) {
	wantEvents(t, "[^u]: never used\n",
		"+footnotes", "+footnote(label=u)", `text("never used")`, "-footnote", "-footnotes")
	wantRender(t, "[^u]: never used\n", "Footnotes\n[u] never used\n")
	// Both sections may appear, footnotes first (spec §10).
	wantPlain(t, "text\n\n[^n]: note\n\n[r]: /url\n",
		"text\n\nFootnotes\n[n] note\n\nReferences\n[r]: /url\n")
	// A definition body is inline content.
	wantRender(t, "[^n]: see *this*\n", "Footnotes\n[n] see this\n")
}

// A reference hint is never turned into a link by a later definition (§16).
func TestReferenceHintsStayHints(t *testing.T) {
	got := renderOf(t, "See [label][ref].\n\n[ref]: http://x.com\n")
	body := got[:strings.Index(got, "References")]
	if strings.Contains(body, osc8Prefix) {
		t.Errorf("a definition made an earlier hint clickable: %q", body)
	}
	if !strings.Contains(body, "ref:[ref]") {
		t.Errorf("hint annotation missing: %q", body)
	}
}

// Only the destination of a rendered definition is clickable (spec §12.9).
func TestReferenceSectionHyperlink(t *testing.T) {
	got := renderOf(t, "[a]: http://x.com \"T\"\n")
	if !strings.Contains(got, osc8Open("http://x.com")) {
		t.Errorf("destination is not a hyperlink: %q", got)
	}
	if stripOSC(got) != "References\n[a]: http://x.com \"T\"\n" {
		t.Errorf("visible text changed: %q", stripOSC(got))
	}
	var buf strings.Builder
	s := New(&buf, WithTheme(PlainTheme), WithHyperlinks(false))
	if err := s.Render("[a]: http://x.com\n"); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "References\n[a]: http://x.com\n" {
		t.Errorf("got %q", buf.String())
	}
}
