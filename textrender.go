package mdterm

import "bytes"

// Terminal presentation of text events (spec §12.7, §13).
//
// Verbatim block content is written one line at a time so that no style spans a
// line ending, which is what keeps a code block's background from bleeding
// across the terminal's own wrapping.

func (r *renderer) text(k textKind, b []byte) error {
	if r.inRefs && k == textNormal {
		return r.refText(b)
	}
	switch k {
	case textHardBreak, textSoftBreak:
		if err := r.beginContent(); err != nil {
			return err
		}
		return r.writeString("\n")

	case textCode:
		if r.inCode {
			return r.codeText(b)
		}
		if err := r.beginContent(); err != nil {
			return err
		}
		return r.write(b)

	case textHTML:
		return r.htmlText(b)

	case textNull:
		if err := r.beginContent(); err != nil {
			return err
		}
		return r.writeString("�")

	case textEntity:
		if err := r.beginContent(); err != nil {
			return err
		}
		if s, ok := decodeEntity(b); ok {
			return r.writeString(s)
		}
		// Unknown or malformed references stay verbatim (spec §9.8).
		return r.write(b)

	default:
		if len(b) == 0 {
			return nil
		}
		if err := r.beginContent(); err != nil {
			return err
		}
		return r.write(b)
	}
}

// codeText renders verbatim block content one line at a time so the code style
// never spans a line ending. A recognised language routes it through the
// highlighter instead (spec §12.7).
func (r *renderer) codeText(b []byte) error {
	if len(b) > 0 {
		r.codeEmpty = false
	}
	if r.hl.on {
		return r.hl.write(r, b)
	}
	for len(b) > 0 {
		line := b
		nl := bytes.IndexByte(b, '\n')
		if nl >= 0 {
			line, b = b[:nl], b[nl+1:]
		} else {
			b = nil
		}
		if err := r.beginContent(); err != nil {
			return err
		}
		if len(line) > 0 {
			if err := r.writeStyle(r.theme.CodeBlock.On); err != nil {
				return err
			}
			if err := r.write(line); err != nil {
				return err
			}
			if err := r.writeStyle(r.theme.CodeBlock.Off); err != nil {
				return err
			}
		}
		if nl >= 0 {
			if err := r.writeString("\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

// codeToken emits one classified run of highlighted code. A token that carries
// a class style is wrapped in the block style and closed with a reset, so no
// attribute reaches the next one. A token without one — ordinary content and
// whitespace — rides on the block style already in effect, which keeps the code
// background continuous (spec §12.7).
func (r *renderer) codeToken(class hlClass, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	st := r.theme.codeTokenStyle(class)
	if st.On == "" {
		if !r.codeBase {
			if err := r.writeStyle(r.theme.CodeBlock.On); err != nil {
				return err
			}
			r.codeBase = true
		}
		return r.write(b)
	}
	if err := r.writeStyle(r.theme.CodeBlock.On + st.On); err != nil {
		return err
	}
	if err := r.write(b); err != nil {
		return err
	}
	off := st.Off
	if off == "" {
		off = r.theme.CodeBlock.Off
	}
	r.codeBase = false
	return r.writeStyle(off)
}
