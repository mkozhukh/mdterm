package mdterm

import "bytes"

// lineScanner turns arbitrarily chunked input into complete logical lines
// (spec §6.1). LF, CRLF, and a lone CR are all line endings; a CR that is the
// last byte of non-final input is held back so a CRLF split across writes stays
// one ending.
//
// Line payloads exclude the ending bytes. Consumed input is dropped so that a
// long document does not stay resident (spec §6.3): only the trailing partial
// line is retained between writes.
type lineScanner struct {
	buf []byte
}

// compactAt is the retained-prefix size above which the scanner copies the
// unconsumed tail to the front of the buffer instead of reslicing.
const compactAt = 4096

// scan feeds p to the scanner and calls fn for every complete line it yields.
func (s *lineScanner) scan(p []byte, fn func(line []byte) error) error {
	s.buf = append(s.buf, p...)
	start := 0
	for start < len(s.buf) {
		i := bytes.IndexAny(s.buf[start:], "\n\r")
		if i < 0 {
			break
		}
		i += start
		end := i + 1
		if s.buf[i] == '\r' {
			if i+1 == len(s.buf) {
				// Trailing CR: an LF may still arrive in the next write.
				break
			}
			if s.buf[i+1] == '\n' {
				end = i + 2
			}
		}
		if err := fn(s.buf[start:i]); err != nil {
			s.consume(end)
			return err
		}
		start = end
	}
	s.consume(start)
	return nil
}

// finish yields the trailing partial line, if any, as the final line and resets
// the scanner. A held CR is a line ending once no more input can arrive.
func (s *lineScanner) finish(fn func(line []byte) error) error {
	rest := s.buf
	s.buf = nil
	switch {
	case len(rest) == 0:
		return nil
	case rest[len(rest)-1] == '\r':
		return fn(rest[:len(rest)-1])
	default:
		return fn(rest)
	}
}

// pending reports whether input is held back waiting for more bytes.
func (s *lineScanner) pending() bool { return len(s.buf) > 0 }

func (s *lineScanner) consume(n int) {
	if n == 0 {
		return
	}
	rest := s.buf[n:]
	if len(rest) == 0 {
		s.buf = s.buf[:0]
		return
	}
	if n >= compactAt {
		s.buf = append(s.buf[:0], rest...)
		return
	}
	s.buf = rest
}
