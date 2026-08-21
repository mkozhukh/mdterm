package mdterm

import (
	"strings"
	"testing"
)

// Stage 4: inline core (spec §9.1–9.4, §9.8, §9.10).

func TestEmphasisAndStrong(t *testing.T) {
	wantEvents(t, "*one*\n", "+para", "+em", `text("one")`, "-em", "-para")
	wantEvents(t, "_one_\n", "+para", "+em", `text("one")`, "-em", "-para")
	wantEvents(t, "**one**\n", "+para", "+strong", `text("one")`, "-strong", "-para")
	wantEvents(t, "***one***\n",
		"+para", "+em", "+strong", `text("one")`, "-strong", "-em", "-para")
	wantEvents(t, "a **b _c_ d** e\n",
		"+para", `text("a ")`, "+strong", `text("b ")`, "+em", `text("c")`, "-em",
		`text(" d")`, "-strong", `text(" e")`, "-para")
	// Intraword underscores stay literal; intraword asterisks do not.
	wantEvents(t, "snake_case_name\n", "+para", `text("snake_case_name")`, "-para")
	wantEvents(t, "a*b*c\n", "+para", `text("a")`, "+em", `text("b")`, "-em", `text("c")`, "-para")
	// Unpaired markers are ordinary text once the paragraph closes.
	wantEvents(t, "2 * 3 * 4\n", "+para", `text("2 * 3 * 4")`, "-para")
	wantEvents(t, "*loose\n", "+para", `text("*")`, `text("loose")`, "-para")
}

func TestStrikethroughAndHighlight(t *testing.T) {
	wantEvents(t, "~~gone~~\n", "+para", "+strike", `text("gone")`, "-strike", "-para")
	wantEvents(t, "~gone~\n", "+para", "+strike", `text("gone")`, "-strike", "-para")
	wantEvents(t, "==hot==\n", "+para", "+mark", `text("hot")`, "-mark", "-para")
	// Run lengths must match, and other lengths stay literal (spec §9.3).
	wantEvents(t, "~~a~\n", "+para", `text("~~")`, `text("a")`, `text("~")`, "-para")
	wantEvents(t, "a ~~~b~~~ c\n", "+para", `text("a ~~~b~~~ c")`, "-para")
	wantEvents(t, "=a=\n", "+para", `text("=a=")`, "-para")
	// Nested content keeps both styles (spec §9.10).
	wantEvents(t, "==a **b**==\n",
		"+para", "+mark", `text("a ")`, "+strong", `text("b")`, "-strong", "-mark", "-para")
}

func TestInlineCode(t *testing.T) {
	wantEvents(t, "`x`\n", "+para", "+code", `codetext("x")`, "-code", "-para")
	wantEvents(t, "``a `b` c``\n", "+para", "+code", "codetext(\"a `b` c\")", "-code", "-para")
	// Delimiters disappear and one space of padding is removed on each side.
	wantEvents(t, "` a `\n", "+para", "+code", `codetext("a")`, "-code", "-para")
	// Markdown inside a code span stays literal.
	wantEvents(t, "`*not em*`\n", "+para", "+code", `codetext("*not em*")`, "-code", "-para")
	// An empty span is still a span.
	wantEvents(t, "`` ``\n", "+para", "+code", `codetext(" ")`, "-code", "-para")
}

// Constructs that begin on one line and end on another resolve without leaking
// their delimiters (spec §19.1).
func TestCrossLineInlineConstructs(t *testing.T) {
	wantEvents(t, "a *b\nc* d\n",
		`text("a ")`, "+para", "+em", `text("b")`, `softbreak("")`, `text("c")`, "-em",
		`text(" d")`, "-para")
	wantEvents(t, "a `b\nc` d\n",
		`text("a ")`, "+para", "+code", `codetext("b c")`, "-code", `text(" d")`, "-para")
	wantEvents(t, "**a\nb**\n",
		"+para", "+strong", `text("a")`, `softbreak("")`, `text("b")`, "-strong", "-para")
}

// An unclosed code span is held to paragraph close and then rendered literally.
func TestUnclosedCodeSpan(t *testing.T) {
	wantEvents(t, "a `b\nc\n",
		`text("a ")`, "+para", "text(\"`\")", `text("b")`, `softbreak("")`, `text("c")`, "-para")
	wantRender(t, "a `b\nc\n", "a `b\nc\n")
}

func TestBackslashEscapes(t *testing.T) {
	wantEvents(t, "\\*not em\\*\n",
		"+para", `text("*")`, `text("not em")`, `text("*")`, "-para")
	wantRender(t, "\\*not em\\*\n", "*not em*\n")
	// A backslash before a non-escapable byte is literal.
	wantEvents(t, "a\\b\n", "+para", `text("a\\b")`, "-para")
}

func TestBreaks(t *testing.T) {
	// Two or more trailing spaces make a hard break; one does not (spec §9.2).
	wantEvents(t, "a  \nb\n", `text("a")`, "+para", `hardbreak("")`, `text("b")`, "-para")
	wantEvents(t, "a \nb\n", `text("a")`, "+para", `softbreak("")`, `text("b")`, "-para")
	wantEvents(t, "a\\\nb\n", `text("a")`, "+para", `hardbreak("")`, `text("b")`, "-para")
	// Both render as a terminal newline in this profile (spec §7.3).
	wantRender(t, "a  \nb\n", "a\nb\n")
	wantRender(t, "a\\\nb\n", "a\nb\n")
}

func TestEntitiesAndNulls(t *testing.T) {
	wantEvents(t, "&amp; &#65; &#x41;\n",
		"+para", `entity("&amp;")`, `text(" ")`, `entity("&#65;")`, `text(" ")`,
		`entity("&#x41;")`, "-para")
	wantRender(t, "&amp; &#65; &#x41;\n", "& A A\n")
	// Unknown and malformed references stay verbatim (spec §9.8).
	wantRender(t, "&nope; &amp\n", "&nope; &amp\n")
	wantRender(t, "a\x00b\n", "a�b\n")
}

// Nested styles survive the resets their inner closers emit (spec §19.3).
func TestNestedStylesSurviveResets(t *testing.T) {
	got := renderThemed(t, "**bold *both* bold**\n", DarkTheme)
	bold, italic := DarkTheme.Bold, DarkTheme.Italic
	want := bold.On + "bold " + italic.On + "both" + italic.Off + bold.On + " bold" +
		bold.Off + "\n"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if stripSGR(got) != "bold both bold\n" {
		t.Errorf("visible text changed: %q", stripSGR(got))
	}
}

// Inline code inside emphasis keeps both, and the emphasis survives the code
// span's reset (spec §11.2).
func TestCodeInsideEmphasis(t *testing.T) {
	got := renderThemed(t, "*a `b` c*\n", DarkTheme)
	if stripSGR(got) != "a b c\n" {
		t.Errorf("visible text: %q", stripSGR(got))
	}
	if !strings.Contains(got, DarkTheme.Code.On) {
		t.Error("code style missing")
	}
	// After the code span closes, italic is reinstated.
	after := got[strings.Index(got, DarkTheme.Code.Off)+len(DarkTheme.Code.Off):]
	if !strings.HasPrefix(after, DarkTheme.Italic.On) {
		t.Errorf("italic was not reapplied after the code span: %q", after)
	}
}

func TestInlineChunkInvariance(t *testing.T) {
	inputs := []string{
		"a *b* c **d** e ~~f~~ g ==h== i\n",
		"a *b\nc* d\n",
		"`code across\nlines` tail\n",
		"***deep **nest** more***\n",
		"&amp;&#x2764;&nope;\n",
		"trailing  \nhard break\n",
		"esc \\* \\` \\\\ done\n",
		"Setext\n===\nafter\n",
	}
	for _, in := range inputs {
		t.Run(strings.SplitN(in, "\n", 2)[0], func(t *testing.T) { assertInvariant(t, in) })
	}
}
