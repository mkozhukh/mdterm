package mdterm

import "bytes"

// Terminal presentation of the deferred reference section (spec §12.9).
//
// Reference definitions are accumulated by line rather than written as they
// arrive, so that only the destination of each one is wrapped in a hyperlink.

// maxRefLine bounds the accumulated reference-definition line; past it the
// bytes stream out raw rather than growing without limit (spec §12.9, §18.2).
const maxRefLine = 4096

// refText accumulates reference-definition text by line, so that only the
// visible destination is wrapped in a hyperlink (spec §12.9).
func (r *renderer) refText(b []byte) error {
	r.refBuf = append(r.refBuf, b...)
	for {
		i := bytes.IndexByte(r.refBuf, '\n')
		if i < 0 {
			if len(r.refBuf) > maxRefLine {
				return r.refFlush()
			}
			return nil
		}
		if err := r.refDefLine(r.refBuf[:i]); err != nil {
			return err
		}
		r.refBuf = r.refBuf[:copy(r.refBuf, r.refBuf[i+1:])]
	}
}

// refFlush emits a partial reference line without hyperlink treatment.
func (r *renderer) refFlush() error {
	if len(r.refBuf) == 0 {
		return nil
	}
	err := r.refDefLine(r.refBuf)
	r.refBuf = r.refBuf[:0]
	return err
}

// refDefLine renders one definition in source-like form, with its destination
// clickable when OSC 8 is enabled (spec §12.9).
func (r *renderer) refDefLine(line []byte) error {
	if err := r.beginContent(); err != nil {
		return err
	}
	if err := r.writeStyle(r.theme.URL.On); err != nil {
		return err
	}
	head, dest, tail := splitRefDef(line)
	if err := r.write(head); err != nil {
		return err
	}
	link := r.links && len(dest) > 0
	if link {
		if err := r.writeStyle(osc8Open(string(dest))); err != nil {
			return err
		}
	}
	if err := r.write(dest); err != nil {
		return err
	}
	if link {
		if err := r.writeStyle(osc8Close); err != nil {
			return err
		}
	}
	if err := r.write(tail); err != nil {
		return err
	}
	if err := r.writeStyle(r.theme.URL.Off); err != nil {
		return err
	}
	if err := r.reapply(); err != nil {
		return err
	}
	return r.writeString("\n")
}

// splitRefDef separates "[label]: " from the destination and whatever title
// follows it.
func splitRefDef(line []byte) (head, dest, tail []byte) {
	i := bytes.Index(line, []byte("]: "))
	if i < 0 {
		return line, nil, nil
	}
	head, rest := line[:i+3], line[i+3:]
	if len(rest) > 0 && rest[0] == '<' {
		if j := bytes.IndexByte(rest, '>'); j > 0 {
			return line[:i+4], rest[1:j], rest[j:]
		}
	}
	if sp := bytes.IndexByte(rest, ' '); sp >= 0 {
		return head, rest[:sp], rest[sp:]
	}
	return head, rest, nil
}
