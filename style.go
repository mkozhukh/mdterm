package mdterm

import "strings"

// Terminal style bookkeeping (spec §11.2).
//
// A reset clears every SGR attribute, including the enclosing ones, so anything
// that emits a reset must reapply the styles that are still active. Emphasis is
// tracked as nesting counts rather than a stack, so bold, italic, strike, and
// underline can be recomposed in a stable order after any reset.

// maxStyleDepth caps the block and isolated stacks defensively (spec §18.2).
// Pushes past the cap are dropped and their matching pops are absorbed, so the
// stacks can never underflow.
const maxStyleDepth = 64

type emphAttr uint8

const (
	attrBold emphAttr = iota
	attrItalic
	attrStrike
	attrUnderline
	numEmphAttrs
)

type styleState struct {
	theme *Theme

	block        []Style // block-level styles, innermost last
	blockDropped int
	iso          []Style // isolated span styles: link, code, image, highlight, footnote
	isoDropped   int
	emph         [numEmphAttrs]int
}

func (s *styleState) pushBlock(st Style) {
	if len(s.block) >= maxStyleDepth {
		s.blockDropped++
		return
	}
	s.block = append(s.block, st)
}

func (s *styleState) popBlock() {
	if s.blockDropped > 0 {
		s.blockDropped--
		return
	}
	if n := len(s.block); n > 0 {
		s.block = s.block[:n-1]
	}
}

func (s *styleState) pushIsolated(st Style) {
	if len(s.iso) >= maxStyleDepth {
		s.isoDropped++
		return
	}
	s.iso = append(s.iso, st)
}

// popIsolated removes the innermost isolated style and reports its closing
// sequence. The caller reapplies what remains.
func (s *styleState) popIsolated() (Style, bool) {
	if s.isoDropped > 0 {
		s.isoDropped--
		return Style{}, false
	}
	n := len(s.iso)
	if n == 0 {
		return Style{}, false
	}
	st := s.iso[n-1]
	s.iso = s.iso[:n-1]
	return st, true
}

func (s *styleState) addEmph(a emphAttr) {
	if s.emph[a] < maxStyleDepth {
		s.emph[a]++
	}
}

func (s *styleState) removeEmph(a emphAttr) {
	if s.emph[a] > 0 {
		s.emph[a]--
	}
}

// active builds the sequence that reinstates every style currently in effect,
// in the order of spec §11.2: innermost block style, isolated styles from
// outermost to innermost, then the combined emphasis attributes.
func (s *styleState) active() string {
	var b strings.Builder
	if n := len(s.block); n > 0 {
		b.WriteString(s.block[n-1].On)
	}
	for _, st := range s.iso {
		b.WriteString(st.On)
	}
	if s.theme != nil {
		if s.emph[attrBold] > 0 {
			b.WriteString(s.theme.Bold.On)
		}
		if s.emph[attrItalic] > 0 {
			b.WriteString(s.theme.Italic.On)
		}
		if s.emph[attrStrike] > 0 {
			b.WriteString(s.theme.Strike.On)
		}
		if s.emph[attrUnderline] > 0 {
			b.WriteString(StyleUnderline)
		}
	}
	return b.String()
}

// styled reports whether any style is currently active.
func (s *styleState) styled() bool {
	if len(s.block) > 0 || len(s.iso) > 0 {
		return true
	}
	for _, n := range s.emph {
		if n > 0 {
			return true
		}
	}
	return false
}
