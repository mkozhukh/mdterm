package mdterm

import (
	"strings"
	"testing"
)

// Stage 5: links, images, autolinks, and unresolved reference hints
// (spec §9.5, §9.6, §13.3, §13.4, §13.6).

// renderPlainLinks renders without OSC 8, so destinations are visible text.
func renderPlainLinks(t *testing.T, input string) string {
	t.Helper()
	var buf strings.Builder
	s := New(&buf, WithTheme(PlainTheme), WithHyperlinks(false))
	if err := s.Render(input); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestInlineLinks(t *testing.T) {
	wantEvents(t, "[label](/url)\n",
		"+para", "+link(dest=/url)", `text("label")`, "-link", "-para")
	wantEvents(t, "[label](/url \"a title\")\n",
		"+para", "+link(dest=/url,title=a title)", `text("label")`, "-link", "-para")
	wantEvents(t, "[a *b*](<x y>)\n",
		"+para", "+link(dest=x y)", `text("a ")`, "+em", `text("b")`, "-em", "-link", "-para")
	// An inline link is never mistaken for a reference (spec §19.2).
	for _, e := range eventsOf(t, "[label](/url)\n") {
		if strings.HasPrefix(e, "+reflink") {
			t.Error("inline link produced a reference hint")
		}
	}
	// A destination the parentheses do not close is not a link.
	wantEvents(t, "[label](/url\n", "+para", "+reflink(label=label)", `text("label")`,
		"-reflink", `text("(/url")`, "-para")
}

func TestImages(t *testing.T) {
	wantEvents(t, "![alt](/pic.png)\n",
		"+para", "+image(dest=/pic.png)", `text("alt")`, "-image", "-para")
	wantRender(t, "![alt](/pic.png)\n", osc8Open("/pic.png")+"[IMG: alt]"+osc8Close+"\n")
	if got, want := renderPlainLinks(t, "![alt](/pic.png)\n"), "[IMG: alt] (/pic.png)\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := renderPlainLinks(t, "![alt](/p.png \"T\")\n"), "[IMG: alt] (/p.png \"T\")\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Images may contain links; links may not contain links.
	wantEvents(t, "[a ![b](/i) c](/u)\n",
		"+para", "+link(dest=/u)", `text("a ")`, "+image(dest=/i)", `text("b")`, "-image",
		`text(" c")`, "-link", "-para")
}

func TestAngleAutolinks(t *testing.T) {
	wantEvents(t, "<https://x.example/p>\n",
		"+para", "+link(dest=https://x.example/p,auto)", `text("https://x.example/p")`,
		"-link", "-para")
	// An email destination gains a mail scheme (spec §9.5).
	wantEvents(t, "<who@x.example>\n",
		"+para", "+link(dest=mailto:who@x.example,auto)", `text("who@x.example")`,
		"-link", "-para")
	// Neither a scheme nor an address: ordinary text.
	wantEvents(t, "a < b > c\n", "+para", `text("a < b > c")`, "-para")
}

func TestPermissiveAutolinks(t *testing.T) {
	wantEvents(t, "see https://x.example/p now\n",
		"+para", `text("see ")`, "+link(dest=https://x.example/p,auto)",
		`text("https://x.example/p")`, "-link", `text(" now")`, "-para")
	// A bare www address gains a web scheme for the hyperlink metadata.
	wantEvents(t, "www.x.example\n",
		"+para", "+link(dest=http://www.x.example,auto)", `text("www.x.example")`,
		"-link", "-para")
	wantEvents(t, "who@x.example\n",
		"+para", "+link(dest=mailto:who@x.example,auto)", `text("who@x.example")`,
		"-link", "-para")
	// Boundary punctuation and unbalanced closers stay outside the address.
	wantEvents(t, "(https://x.example/a.)\n",
		"+para", `text("(")`, "+link(dest=https://x.example/a,auto)",
		`text("https://x.example/a")`, "-link", `text(".)")`, "-para")
	// Balanced parentheses belong to the address.
	wantEvents(t, "https://x.example/a_(b)\n",
		"+para", "+link(dest=https://x.example/a_(b),auto)",
		`text("https://x.example/a_(b)")`, "-link", "-para")
	// Not at a token boundary, and not a plausible host.
	wantEvents(t, "x-https://y\n", "+para", `text("x-https://y")`, "-para")
	wantEvents(t, "www.\n", "+para", `text("www.")`, "-para")
}

// Reference links and images emit hints without any definition (spec §19.2).
func TestReferenceHints(t *testing.T) {
	wantEvents(t, "[text][id]\n",
		"+para", "+reflink(label=id)", `text("text")`, "-reflink", "-para")
	wantEvents(t, "[text][]\n",
		"+para", "+reflink(label=text)", `text("text")`, "-reflink", "-para")
	wantEvents(t, "[text]\n",
		"+para", "+reflink(label=text)", `text("text")`, "-reflink", "-para")
	wantEvents(t, "![alt][id]\n",
		"+para", "+refimage(label=id)", `text("alt")`, "-refimage", "-para")
	wantRender(t, "[text][id]\n", "text ref:[id]\n")
	wantRender(t, "![alt][id]\n", "[IMG: alt (ref:[id])]\n")
	// A hint is never clickable, whatever the definition situation (spec §16).
	if strings.Contains(renderOf(t, "[text][id]\n"), osc8Prefix) {
		t.Error("a reference hint was made clickable")
	}
}

// OSC 8 output is well formed and sanitized; disabling it exposes the
// destination as visible text (spec §19.3).
func TestHyperlinkOutput(t *testing.T) {
	wantRender(t, "[label](/url)\n", osc8Open("/url")+"label"+osc8Close+"\n")
	if got, want := renderPlainLinks(t, "[label](/url)\n"), "label (/url)\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Controls, spaces, and non-ASCII bytes cannot reshape the sequence.
	got := renderOf(t, "[x](<a b\x1b\x07é>)\n")
	if strings.Count(got, osc8Prefix) != 2 || strings.Count(got, osc8Suffix) != 2 {
		t.Errorf("malformed hyperlink sequence: %q", got)
	}
	meta := got[len(osc8Prefix):strings.Index(got, osc8Suffix)]
	if meta != "a%20b%1B%07%C3%A9" {
		t.Errorf("destination metadata was not sanitized: %q", meta)
	}
	if stripSGR(stripOSC(got)) != "x\n" {
		t.Errorf("visible text: %q", stripSGR(stripOSC(got)))
	}
}

// A link label keeps its own styling and restores the surrounding style.
func TestLinkStyling(t *testing.T) {
	got := renderThemed(t, "a *[b](/u) c*\n", DarkTheme)
	if stripSGR(stripOSC(got)) != "a b c\n" {
		t.Errorf("visible text: %q", stripSGR(stripOSC(got)))
	}
	if !strings.Contains(got, DarkTheme.Link.On) {
		t.Error("link style missing")
	}
	// Closing the link resets every attribute, so the italic must come back.
	if !strings.Contains(got, DarkTheme.Link.Off+DarkTheme.Italic.On) {
		t.Errorf("italic was not reapplied after the link: %q", got)
	}
}

func TestLinkChunkInvariance(t *testing.T) {
	inputs := []string{
		"[a](/b) and ![c](/d \"t\")\n",
		"a [multi\nline](/u) b\n",
		"[held](/url\ncontinues) after\n",
		"text https://x.example/p, and who@x.example.\n",
		"[hint][id] and [other]\n",
		"<https://x.example> <who@x.example>\n",
	}
	for _, in := range inputs {
		t.Run(strings.SplitN(in, "\n", 2)[0], func(t *testing.T) { assertInvariant(t, in) })
	}
}
