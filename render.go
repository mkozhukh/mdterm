package mdterm

// Terminal presentation of parser events (spec §11, §12).
//
// This file holds the renderer's state and the line machinery every other
// render file writes through: the container prefix, the armed blank separator,
// and the style bookkeeping that a reset forces to be reapplied.

const (
	ruleWidth       = 16
	ruleChar        = "─"
	imagePrefix     = "[IMG: "
	emptyCodeMarker = "␣ " // keeps an empty code block visible (spec §12.7)
	quoteBar        = "│ " // one quote or admonition depth (spec §12.4)
	bulletMark      = "• "
	taskChecked     = "[✓] "
	taskUnchecked   = "[ ] "
)

// prefixPart is one component of the line prefix that every displayed line
// inside a container carries (spec §12.4, §12.6). bar marks the parts that a
// blank separator line keeps; trailing indentation parts are dropped there so
// no line ends in whitespace.
type prefixPart struct {
	style Style
	text  string
	bar   bool
}

type renderer struct {
	out   *spool
	theme Theme
	width int
	links bool

	styles styleState

	pending     bool // a blank separator is armed (spec §11.4)
	atLineStart bool // no visible content on the current output line
	started     bool // some visible content has been emitted
	afterMarker bool // a list marker was just written and nothing followed it

	inCode    bool
	codeEmpty bool
	codeBase  bool        // the code block's base style is still in effect
	hl        highlighter // incremental code highlighting (spec §12.7)

	prefix  []prefixPart // container line prefix, outermost first
	dropped int          // prefix pushes refused by the depth cap
	lists   []listFrame

	// HTML scanning state, which must survive callback boundaries (spec §12.8)
	hmode  htmlMode
	hbuf   []byte
	hstack []string // recognized presentation tags that are open
	hHid   bool     // a comment was hidden and its line may still be empty

	inRefs bool   // inside the deferred reference section (spec §12.9)
	refBuf []byte // one reference-definition line under accumulation

	// The open table. While a cell is open every write is redirected into its
	// buffer instead of reaching the sink (spec §11.3, §14).
	tbl     *tableRender
	inCell  bool
	cellBuf []byte

	frames []spanDetail // link, image, and reference detail awaiting its close
}

func newRenderer(out *spool, theme Theme, width int, links bool) *renderer {
	r := &renderer{out: out, theme: theme, width: width, links: links, atLineStart: true}
	r.styles.theme = &r.theme
	return r
}

// styled emits one run of content wrapped in its own style, which is the shape
// of every marker, label, and prefix the renderer writes. Callers that must
// return to the surrounding body styling reapply afterwards themselves: a
// closing sequence is a reset, and where it may be followed is a decision that
// belongs at the call site (spec §11.2).
func (r *renderer) styled(st Style, s string) error {
	if err := r.writeStyle(st.On); err != nil {
		return err
	}
	if err := r.writeString(s); err != nil {
		return err
	}
	return r.writeStyle(st.Off)
}

// endBlock finishes a block's last line and arms the separator that precedes
// whatever follows (spec §11.4).
func (r *renderer) endBlock() error {
	if err := r.newline(); err != nil {
		return err
	}
	r.arm()
	return nil
}

// beginContent prepares the output for visible content: it flushes the armed
// blank separator and, at the start of a line, writes the container prefix. It
// runs before any visible content, including text and span openers, because
// streamed text can precede the block enter event that would otherwise have
// flushed it (spec §11.4).
func (r *renderer) beginContent() error {
	// Inside a cell there is no line to prefix and no separator to flush: the
	// table lays its own content out later (spec §11.3).
	if r.inCell {
		return nil
	}
	if err := r.flushSeparator(); err != nil {
		return err
	}
	if r.atLineStart {
		return r.writePrefix(false)
	}
	return nil
}

// flushSeparator emits the armed blank line. Inside a quote the blank line
// itself carries the quote bar (spec §11.4).
func (r *renderer) flushSeparator() error {
	if !r.pending {
		return nil
	}
	r.pending = false
	// Nothing to separate from at the start of the document.
	if !r.started {
		return nil
	}
	if err := r.newline(); err != nil {
		return err
	}
	if err := r.writePrefix(true); err != nil {
		return err
	}
	return r.writeString("\n")
}

// writePrefix emits the container prefix for a line that is about to begin.
// Prefix styling is closed before the body content, after which the active body
// styles are restored (spec §12.4).
func (r *renderer) writePrefix(blank bool) error {
	n := len(r.prefix)
	if blank {
		// A blank line keeps the bars but not the indentation after them.
		for n > 0 && !r.prefix[n-1].bar {
			n--
		}
	}
	if n == 0 {
		return nil
	}
	for i := 0; i < n; i++ {
		if err := r.writePart(r.prefix[i]); err != nil {
			return err
		}
	}
	return r.reapply()
}

// writePart emits one prefix component with its own styling. It does not
// reapply the body styles afterwards: writePrefix does that once, after every
// part has been written.
func (r *renderer) writePart(part prefixPart) error {
	return r.styled(part.style, part.text)
}

// pushPrefix and popPrefix keep the prefix stack bounded (spec §18.2); pushes
// past the cap are dropped and their pops absorbed, so it cannot underflow.
func (r *renderer) pushPrefix(part prefixPart) {
	if len(r.prefix) >= maxStyleDepth {
		r.dropped++
		return
	}
	r.prefix = append(r.prefix, part)
}

func (r *renderer) popPrefix() {
	if r.dropped > 0 {
		r.dropped--
		return
	}
	if n := len(r.prefix); n > 0 {
		r.prefix = r.prefix[:n-1]
	}
}

// arm schedules one blank line before the next visible content.
func (r *renderer) arm() { r.pending = true }

// closeBlockStyle ends the innermost block style and reinstates what remains.
func (r *renderer) closeBlockStyle() error {
	var off string
	if n := len(r.styles.block); n > 0 {
		off = r.styles.block[n-1].Off
	}
	r.styles.popBlock()
	if err := r.writeStyle(off); err != nil {
		return err
	}
	return r.reapply()
}

// reapply reinstates the active styles after a reset (spec §11.2).
func (r *renderer) reapply() error {
	return r.writeStyle(r.styles.active())
}

// newline ends the current output line unless it is already empty.
func (r *renderer) newline() error {
	if r.atLineStart {
		return nil
	}
	return r.writeString("\n")
}

// write emits visible content. Line-start and document-start bookkeeping follows
// content only, never style sequences, so a theme cannot change the structure of
// the output (spec §15).
func (r *renderer) write(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if r.inCell {
		r.cellAppend(b)
		return nil
	}
	if err := r.out.write(b); err != nil {
		return err
	}
	r.atLineStart = b[len(b)-1] == '\n'
	r.started, r.afterMarker = true, false
	return nil
}

func (r *renderer) writeString(s string) error {
	if s == "" {
		return nil
	}
	if r.inCell {
		r.cellAppend([]byte(s))
		return nil
	}
	if err := r.out.writeString(s); err != nil {
		return err
	}
	r.atLineStart = s[len(s)-1] == '\n'
	r.started, r.afterMarker = true, false
	return nil
}

// writeStyle emits a style sequence, which is invisible and therefore does not
// start a line or count as content.
func (r *renderer) writeStyle(s string) error {
	if s == "" {
		return nil
	}
	if r.inCell {
		r.cellAppend([]byte(s))
		return nil
	}
	return r.out.writeString(s)
}

// writeRaw emits a line that already carries its own style sequences, such as a
// laid-out table line. It counts as visible content even though its last byte
// belongs to an escape sequence.
func (r *renderer) writeRaw(s string) error {
	if s == "" {
		return nil
	}
	if err := r.out.writeString(s); err != nil {
		return err
	}
	r.atLineStart = s[len(s)-1] == '\n'
	r.started, r.afterMarker = true, false
	return nil
}

// finish lets stateful renderer subsystems flush before the spool is drained
// (spec §10, steps 9 and 10).
func (r *renderer) finish() error {
	if err := r.htmlFinish(); err != nil {
		return err
	}
	return r.out.flush()
}
