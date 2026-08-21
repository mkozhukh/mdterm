package mdterm

import (
	"strings"
	"testing"
)

func TestBlockQuoteEvents(t *testing.T) {
	wantEvents(t, "> a\n",
		"+quote", "+para", `text("a")`, "-para", "-quote")
	// A blank line ends the quote; the next one starts a new container.
	wantEvents(t, "> a\n\n> b\n",
		"+quote", "+para", `text("a")`, "-para", "-quote",
		"+quote", "+para", `text("b")`, "-para", "-quote")
	// Nesting is by marker count.
	wantEvents(t, ">> deep\n",
		"+quote", "+quote", "+para", `text("deep")`, "-para",
		"-quote", "-quote")
}

// Paragraph continuation text keeps an unmatched container open (spec §8.1).
func TestLazyContinuation(t *testing.T) {
	wantRender(t, "> a\nlazy\n", "│ a\n│ lazy\n")
	// A line that would start a block is not continuation text.
	wantRender(t, "> a\n# head\n", "│ a\n\nhead\n")
	wantRender(t, "> a\n\nplain\n", "│ a\n\nplain\n")
}

func TestQuotePrefixOnEveryLine(t *testing.T) {
	in := "> ## Head\n> \n> ```go\n> x := 1\n> ```\n> \n> ---\n"
	want := "│ ## Head\n│ \n│ go\n│ x := 1\n│ \n│ " + strings.Repeat("─", ruleWidth) + "\n"
	wantRender(t, in, want)
	assertInvariant(t, in)
}

func TestListEvents(t *testing.T) {
	wantEvents(t, "- a\n- b\n",
		"+ul(marker=-)",
		"+item", "+para", `text("a")`, "-para", "-item",
		"+item", "+para", `text("b")`, "-para", "-item",
		"-ul")
	// A different bullet starts a new list.
	wantEvents(t, "- a\n* b\n",
		"+ul(marker=-)", "+item", "+para", `text("a")`, "-para", "-item", "-ul",
		"+ul(marker=*)", "+item", "+para", `text("b")`, "-para", "-item", "-ul")
}

func TestListPresentation(t *testing.T) {
	wantRender(t, "- a\n- b\n", "• a\n• b\n")
	// Display numbering starts at the parsed number and then advances by one,
	// whatever the later source markers say (spec §8.6).
	wantRender(t, "5) five\n9) six\n", "5) five\n6) six\n")
	// Nested levels indent by the width of the parent marker.
	wantRender(t, "- a\n  - b\n- c\n", "• a\n  • b\n• c\n")
	// Continuation lines line up with the item content.
	wantRender(t, "- item\n  continued\n", "• item\n  continued\n")
	// Nested counters are independent and the parent resumes afterwards.
	wantRender(t, "1. one\n   1. inner\n2. two\n", "1. one\n   1. inner\n2. two\n")
}

func TestTaskItems(t *testing.T) {
	wantEvents(t, "- [ ] todo\n",
		"+ul(marker=-)", "+item(task)", "+para", `text("todo")`, "-para",
		"-item", "-ul")
	wantRender(t, "- [ ] todo\n- [x] done\n", taskUnchecked+"todo\n"+taskChecked+"done\n")
	// Ordered sequencing still belongs to the list (spec §12.6).
	wantRender(t, "1. [ ] a\n2. [x] b\n", taskUnchecked+"a\n"+taskChecked+"b\n")
	// A bracket that is not a checkbox is ordinary inline content.
	wantRender(t, "- [y] no\n", "• y ref:[y] no\n")
}

// Later blank-line evidence separates the following item without rewriting the
// earlier ones (spec §8.6, §16).
func TestLooseListSeparation(t *testing.T) {
	wantRender(t, "- one\n- two\n", "• one\n• two\n")
	wantRender(t, "- one\n\n- two\n", "• one\n\n• two\n")
	wantRender(t, "- one\n- two\n\n- three\n", "• one\n• two\n\n• three\n")
	// Two blocks inside one item are always separated.
	wantRender(t, "- one\n\n  two\n", "• one\n\n  two\n")
	if got := eventsOf(t, "- one\n\n- two\n"); !strings.Contains(strings.Join(got, " "), "+item(loose)") {
		t.Errorf("blank line did not mark the second item loose: %v", got)
	}
}

func TestListsAndQuotesNest(t *testing.T) {
	wantRender(t, "> - a\n> - b\n", "│ • a\n│ • b\n")
	// A container opening on a marker line stays on it.
	wantRender(t, "- > q\n", "• │ q\n")
	wantRender(t, "- - deep\n", "• • deep\n")
	// Indented code inside an item keeps the item's prefix.
	wantRender(t, "- a\n\n      code\n", "• a\n\n  code\n")
}

func TestAdmonitions(t *testing.T) {
	wantEvents(t, "> [!NOTE]\n> Careful.\n",
		"+admonition(admon=note)", "+para", `text("Careful.")`, "-para",
		"-admonition")
	wantRender(t, "> [!WARNING]\n> Watch out.\n", "[warning]\n│ Watch out.\n")
	// The type is normalized and unknown types still open an admonition.
	wantRender(t, "> [!Tip]\n> Try it.\n", "[tip]\n│ Try it.\n")
	wantRender(t, "> [!FUTURE]\n> Later.\n", "[future]\n│ Later.\n")
	// A bracket that is not a tag stays quote content.
	wantRender(t, "> [!nope!] text\n", "│ !nope! ref:[!nope!] text\n")
	// Each type gets its own colour, and styling stays invisible.
	styled := renderThemed(t, "> [!CAUTION]\n> Stop.\n", DarkTheme)
	if !strings.Contains(styled, DarkTheme.Admonition["caution"].On) {
		t.Errorf("caution style missing from %q", styled)
	}
	if stripSGR(styled) != "[caution]\n│ Stop.\n" {
		t.Errorf("visible text changed: %q", stripSGR(styled))
	}
}

// A list item may interrupt a paragraph only when it has content and, if
// ordered, starts at one; continuing an open list has no such restriction.
func TestListInterruption(t *testing.T) {
	wantRender(t, "The count is\n14. not a list\n", "The count is\n14. not a list\n")
	wantRender(t, "1. one\n2. two\n", "1. one\n2. two\n")
	wantRender(t, "text\n- item\n", "text\n\n• item\n")
	// A lone dash after a paragraph is a Setext underline, not an empty item.
	wantRender(t, "text\n-\n", "## text\n")
}

// Nesting past the cap must not unbalance the event stream (spec §18.2).
func TestContainerDepthCap(t *testing.T) {
	in := strings.Repeat("> ", maxContainerDepth+20) + "deep\n"
	out := renderOf(t, in)
	if !strings.Contains(out, "deep") {
		t.Errorf("content lost at depth: %q", out)
	}
	assertInvariant(t, in)
}
