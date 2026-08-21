package mdterm

// Terminal presentation of inline spans (spec §13).
//
// Spans nest, so every opener records what its closer has to undo: emphasis as
// a nesting count, isolated styles as a stack, and link and image detail as a
// frame. Closing one reinstates whatever styling remains in effect.

func (r *renderer) enterSpan(k spanKind, d *spanDetail) error {
	if err := r.beginContent(); err != nil {
		return err
	}
	switch k {
	case spanEmphasis:
		return r.openEmph(attrItalic, r.theme.Italic)
	case spanStrong:
		return r.openEmph(attrBold, r.theme.Bold)
	case spanStrike:
		return r.openEmph(attrStrike, r.theme.Strike)
	case spanCode:
		return r.openIso(r.theme.Code)
	case spanHighlight:
		return r.openIso(r.theme.Highlight)
	case spanLink:
		return r.openLink(d)
	case spanFootnoteRef:
		// The span carries no text: the label is its whole presentation
		// (spec §13.5).
		label := ""
		if d != nil {
			label = d.Label
		}
		if err := r.styled(r.theme.Footnote, "["+label+"]"); err != nil {
			return err
		}
		return r.reapply()

	case spanRefLink:
		r.pushFrame(d)
		return r.openIso(r.theme.Link)
	case spanImage, spanRefImage:
		return r.openImage(k, d)
	}
	return nil
}

func (r *renderer) leaveSpan(k spanKind) error {
	switch k {
	case spanEmphasis:
		return r.closeEmph(attrItalic, r.theme.Italic)
	case spanStrong:
		return r.closeEmph(attrBold, r.theme.Bold)
	case spanStrike:
		return r.closeEmph(attrStrike, r.theme.Strike)
	case spanCode, spanHighlight:
		return r.closeIso()
	case spanLink:
		return r.closeLink()
	case spanRefLink:
		if err := r.closeIso(); err != nil {
			return err
		}
		f := r.popFrame()
		return r.annotate(" ", "ref:["+f.Label+"]")
	case spanImage, spanRefImage:
		return r.closeImage(k)
	}
	return nil
}

// openEmph and closeEmph maintain the nesting counts that let bold, italic, and
// strike be recomposed after any reset (spec §11.2).
func (r *renderer) openEmph(a emphAttr, st Style) error {
	r.styles.addEmph(a)
	return r.writeStyle(st.On)
}

func (r *renderer) closeEmph(a emphAttr, st Style) error {
	if err := r.writeStyle(st.Off); err != nil {
		return err
	}
	r.styles.removeEmph(a)
	return r.reapply()
}

// openIso pushes an isolated style; closeIso removes it and reinstates the rest.
func (r *renderer) openIso(st Style) error {
	r.styles.pushIsolated(st)
	return r.writeStyle(st.On)
}

func (r *renderer) closeIso() error {
	st, ok := r.styles.popIsolated()
	if !ok {
		return nil
	}
	if err := r.writeStyle(st.Off); err != nil {
		return err
	}
	return r.reapply()
}

func (r *renderer) pushFrame(d *spanDetail) {
	if d != nil {
		r.frames = append(r.frames, *d)
		return
	}
	r.frames = append(r.frames, spanDetail{})
}

func (r *renderer) popFrame() spanDetail {
	n := len(r.frames)
	if n == 0 {
		return spanDetail{}
	}
	f := r.frames[n-1]
	r.frames = r.frames[:n-1]
	return f
}

// openLink starts a hyperlink. With OSC 8 the label itself becomes clickable
// and no destination is shown; without it the destination follows the label
// (spec §13.3).
func (r *renderer) openLink(d *spanDetail) error {
	r.pushFrame(d)
	if dest := r.frames[len(r.frames)-1].Dest; r.links && dest != "" {
		if err := r.writeStyle(osc8Open(dest)); err != nil {
			return err
		}
	}
	return r.openIso(r.theme.Link)
}

func (r *renderer) closeLink() error {
	if err := r.closeIso(); err != nil {
		return err
	}
	f := r.popFrame()
	if f.Dest == "" {
		return nil
	}
	if r.links {
		return r.writeStyle(osc8Close)
	}
	return r.annotate(" ", "("+f.Dest+")")
}

// openImage renders an image textually, as a label plus its source (spec §13.4).
func (r *renderer) openImage(k spanKind, d *spanDetail) error {
	r.pushFrame(d)
	if k == spanImage {
		if dest := r.frames[len(r.frames)-1].Dest; r.links && dest != "" {
			if err := r.writeStyle(osc8Open(dest)); err != nil {
				return err
			}
		}
	}
	if err := r.openIso(r.theme.Image); err != nil {
		return err
	}
	return r.writeString(imagePrefix)
}

func (r *renderer) closeImage(k spanKind) error {
	f := r.frames[len(r.frames)-1]
	if k == spanRefImage {
		// The annotation sits inside the label, which is still styled.
		if err := r.annotate(" ", "(ref:["+f.Label+"])"); err != nil {
			return err
		}
	}
	if err := r.writeString("]"); err != nil {
		return err
	}
	if err := r.closeIso(); err != nil {
		return err
	}
	r.popFrame()
	if k != spanImage || f.Dest == "" {
		return nil
	}
	if r.links {
		return r.writeStyle(osc8Close)
	}
	suffix := "(" + f.Dest
	if f.Title != "" {
		suffix += " \"" + f.Title + "\""
	}
	return r.annotate(" ", suffix+")")
}

// annotate writes a subdued suffix in the URL style, then reinstates whatever
// styling was in effect.
func (r *renderer) annotate(sep, s string) error {
	if err := r.writeString(sep); err != nil {
		return err
	}
	if err := r.styled(r.theme.URL, s); err != nil {
		return err
	}
	return r.reapply()
}
