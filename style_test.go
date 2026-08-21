package mdterm

import "testing"

func TestActiveStyleOrder(t *testing.T) {
	theme := DarkTheme
	s := styleState{theme: &theme}
	block := Style{On: "<B>", Off: ColorReset}
	link := Style{On: "<L>", Off: ColorReset}
	code := Style{On: "<C>", Off: ColorReset}

	s.pushBlock(block)
	s.pushIsolated(link)
	s.pushIsolated(code)
	s.addEmph(attrBold)
	s.addEmph(attrItalic)

	// Innermost block style, isolated styles outermost first, then emphasis.
	want := "<B><L><C>" + theme.Bold.On + theme.Italic.On
	if got := s.active(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	if st, ok := s.popIsolated(); !ok || st.On != "<C>" {
		t.Fatalf("popIsolated returned %v, %v", st, ok)
	}
	if got, want := s.active(), "<B><L>"+theme.Bold.On+theme.Italic.On; got != want {
		t.Errorf("after pop: got %q, want %q", got, want)
	}
}

// Emphasis is counted, so an inner close does not cancel an outer bold.
func TestEmphasisNesting(t *testing.T) {
	theme := DarkTheme
	s := styleState{theme: &theme}
	s.addEmph(attrBold)
	s.addEmph(attrBold)
	s.removeEmph(attrBold)
	if got := s.active(); got != theme.Bold.On {
		t.Errorf("nested bold was lost: %q", got)
	}
	s.removeEmph(attrBold)
	if got := s.active(); got != "" {
		t.Errorf("bold outlived its closers: %q", got)
	}
}

// Closing events must never underflow the counts or the stacks (spec §11.2).
func TestStyleUnderflow(t *testing.T) {
	theme := PlainTheme
	s := styleState{theme: &theme}
	for i := 0; i < 5; i++ {
		s.removeEmph(attrBold)
		s.popBlock()
		if _, ok := s.popIsolated(); ok {
			t.Fatal("popIsolated reported a style that was never pushed")
		}
	}
	if s.styled() {
		t.Error("state should be empty")
	}
}

// Excessive nesting is capped, and the dropped pushes are absorbed by their
// matching pops (spec §18.2).
func TestStyleDepthCap(t *testing.T) {
	theme := PlainTheme
	s := styleState{theme: &theme}
	const n = maxStyleDepth * 3
	for i := 0; i < n; i++ {
		s.pushIsolated(Style{On: "<x>"})
		s.pushBlock(Style{On: "<y>"})
	}
	if len(s.iso) != maxStyleDepth || len(s.block) != maxStyleDepth {
		t.Fatalf("stacks grew to %d/%d, cap is %d", len(s.iso), len(s.block), maxStyleDepth)
	}
	for i := 0; i < n; i++ {
		s.popIsolated()
		s.popBlock()
	}
	if s.styled() {
		t.Errorf("stacks did not unwind: %d isolated, %d block", len(s.iso), len(s.block))
	}
}
