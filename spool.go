package mdterm

import (
	"bytes"
	"io"
)

// spoolMax bounds the retained partial output line (spec §11.3).
const spoolMax = 4096

// spool coalesces the renderer's many small writes into fewer sink calls. It
// delivers everything up to the last rendered newline, keeping at most one
// bounded partial line, and also flushes when full, ahead of an oversized
// direct write, and at close.
//
// Coalescing is a latency optimisation only: consumers must treat sink chunks
// as arbitrary byte ranges.
type spool struct {
	w   io.Writer
	buf []byte
	err error
}

func newSpool(w io.Writer) *spool {
	return &spool{w: w, buf: make([]byte, 0, spoolMax)}
}

func (s *spool) write(p []byte) error {
	if s.err != nil {
		return s.err
	}
	if len(p) == 0 {
		return nil
	}
	if len(p) >= spoolMax {
		if err := s.flush(); err != nil {
			return err
		}
		return s.emit(p)
	}
	s.buf = append(s.buf, p...)
	if i := bytes.LastIndexByte(s.buf, '\n'); i >= 0 {
		return s.flushN(i + 1)
	}
	if len(s.buf) >= spoolMax {
		return s.flush()
	}
	return nil
}

func (s *spool) writeString(str string) error {
	if s.err != nil {
		return s.err
	}
	if str == "" {
		return nil
	}
	return s.write([]byte(str))
}

// flush delivers everything currently held.
func (s *spool) flush() error { return s.flushN(len(s.buf)) }

func (s *spool) flushN(n int) error {
	if s.err != nil {
		return s.err
	}
	if n == 0 {
		return nil
	}
	if err := s.emit(s.buf[:n]); err != nil {
		return err
	}
	s.buf = append(s.buf[:0], s.buf[n:]...)
	return nil
}

func (s *spool) emit(p []byte) error {
	if _, err := s.w.Write(p); err != nil {
		s.err = err
		return err
	}
	return nil
}
