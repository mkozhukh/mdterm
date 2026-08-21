package mdterm

import (
	"strings"
	"testing"
)

func TestHTMLBlockEvents(t *testing.T) {
	wantEvents(t, "<div>\nhello\n</div>\n",
		"+html", `htmltext("<div>\n")`, `htmltext("hello\n")`, `htmltext("</div>\n")`, "-html")
	// A blank line ends a tag-started block; the terminator line is not it.
	wantEvents(t, "<div>\nx\n\nafter\n",
		"+html", `htmltext("<div>\n")`, `htmltext("x\n")`, "-html",
		"+para", `text("after")`, "-para")
	// Types with an in-line terminator close on the line that carries it.
	wantEvents(t, "<!-- c -->\nafter\n",
		"+html", `htmltext("<!-- c -->\n")`, "-html",
		"+para", `text("after")`, "-para")
}

// Markdown inside an HTML block is not parsed (spec §8.9).
func TestHTMLBlockIsVerbatim(t *testing.T) {
	wantRender(t, "<pre>\nraw *not* md\n</pre>\n", "<pre>\nraw *not* md\n</pre>\n")
	wantRender(t, "<table>\n<tr><td>x</td></tr>\n</table>\n",
		"<table>\n<tr><td>x</td></tr>\n</table>\n")
}

// A block start of the last kind may not interrupt a paragraph (CommonMark).
func TestHTMLBlockInterruption(t *testing.T) {
	wantRender(t, "text\n<div>\nx\n", "text\n\n<div>\nx\n")
	wantRender(t, "text\n<span>\n", "text\n<span>\n")
}

// Comments are hidden completely, and their state survives every chunk
// boundary (spec §12.8, §6.2).
func TestHTMLCommentsAreHidden(t *testing.T) {
	wantRender(t, "<!-- secret -->\nvisible\n", "visible\n")
	wantRender(t, "<!--\nhidden\nlines\n-->\nafter\n", "after\n")
	wantRender(t, "a <!-- inline --> b\n", "a  b\n")
	wantRender(t, "> <!-- c -->\n> visible\n", "│ visible\n")
	for _, c := range chunkings("<!-- se\ncret --\n>\nvisible\n") {
		if got := render(t, c); strings.Contains(got, "cret") {
			t.Errorf("chunking %s leaked comment content: %q", c.name, got)
		}
	}
}

func TestHTMLConstructsVerbatim(t *testing.T) {
	wantRender(t, "<?php echo 1; ?>\n", "<?php echo 1; ?>\n")
	wantRender(t, "<!DOCTYPE html>\n", "<!DOCTYPE html>\n")
	// CDATA loses its markers but keeps its content.
	wantRender(t, "<![CDATA[ raw ]]>\n", " raw \n")
	// Known entities decode; unknown ones stay visible.
	wantRender(t, "<div>AT&amp;T &nope; &lt;x&gt;</div>\n", "<div>AT&T &nope; <x></div>\n")
}

// Recognized presentation tags behave like their Markdown equivalents, and
// everything else stays verbatim (spec §9.9, §13.7).
func TestInlineHTMLTags(t *testing.T) {
	wantRender(t, "a <b>bold</b> b\n", "a bold b\n")
	wantRender(t, "a <em>it</em> b\n", "a it b\n")
	wantRender(t, "a <code>c</code> b\n", "a c b\n")
	wantRender(t, "line<br>next\n", "line\nnext\n")
	wantRender(t, "<span>unknown</span>\n", "<span>unknown</span>\n")
	// A closing tag with no opener is not a style event.
	wantRender(t, "</b> stray\n", "</b> stray\n")
	// Markdown inside a recognized tag is still Markdown.
	wantRender(t, "<b>*em*</b>\n", "em\n")

	styled := renderThemed(t, "a <b>bold</b> b\n", DarkTheme)
	if !strings.Contains(styled, DarkTheme.Bold.On) {
		t.Errorf("bold tag did not apply the bold style: %q", styled)
	}
	if stripSGR(styled) != "a bold b\n" {
		t.Errorf("visible text changed: %q", stripSGR(styled))
	}
}

// Anchors and images behave like their Markdown equivalents (spec §13.7).
func TestInlineHTMLLinks(t *testing.T) {
	got := renderOf(t, `<a href="http://x.com">label</a>`+"\n")
	if stripOSC(got) != "label\n" {
		t.Errorf("visible label changed: %q", stripOSC(got))
	}
	if !strings.Contains(got, osc8Open("http://x.com")) {
		t.Errorf("hyperlink missing from %q", got)
	}
	// Tag and attribute names are matched case-insensitively.
	if up := renderOf(t, `<A HREF='http://x.com'>label</A>`+"\n"); up != got {
		t.Errorf("case changed the result: %q vs %q", up, got)
	}
	// An image shows its alt text and no Markdown image label (spec §13.4).
	var buf strings.Builder
	s := New(&buf, WithTheme(PlainTheme), WithHyperlinks(false))
	if err := s.Render(`<img src="a.png" alt="pic">` + "\n"); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "pic (a.png)\n" {
		t.Errorf("got %q", buf.String())
	}
}

// A tag may span a line ending inside a paragraph; the frontier holds until it
// resolves (spec §8.3, §9.9).
func TestInlineHTMLAcrossLines(t *testing.T) {
	wantRender(t, "a <b>one\ntwo</b> b\n", "a one\ntwo b\n")
	assertInvariant(t, "a <b>one\ntwo</b> b\n")
	// A less-than that never becomes a tag stays literal.
	wantRender(t, "5 < 6 and 7\n", "5 < 6 and 7\n")
	wantRender(t, "a <notatag\n", "a <notatag\n")
}

// A tag stack that hits its depth cap keeps the refused tag verbatim rather
// than opening a style nothing can close afterwards (spec §18.2).
func TestInlineHTMLDepthCap(t *testing.T) {
	deep := strings.Repeat("<b>", maxStyleDepth)
	undeep := strings.Repeat("</b>", maxStyleDepth)
	input := deep + "<i>x</i>" + undeep + "\ntail\n"

	// The refused tag and its closer both stay literal, so the text is intact
	// and the pair stays balanced.
	wantRender(t, input, "<i>x</i>\ntail\n")
	assertInvariant(t, input)

	// No italic is ever opened, so none can survive the document. Before this
	// was fixed the opener was emitted, its closer was not, and everything
	// after the tag stayed italic.
	got := renderThemed(t, input, DarkTheme)
	if strings.Contains(got, DarkTheme.Italic.On) {
		t.Errorf("refused tag still opened a style: %q", got)
	}
}
