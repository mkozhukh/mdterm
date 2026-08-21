// Package mdterm renders a streaming Markdown byte stream as styled terminal
// output, emitting text as soon as its meaning is stable. It is built for
// incremental producers such as LLM responses.
package mdterm

import (
	"errors"
	"io"
)

// ErrClosed is returned when a session is used after Close.
var ErrClosed = errors.New("mdterm: session is closed")

// Option configures a Session.
type Option func(*config)

type config struct {
	theme    Theme
	hasTheme bool
	width    int
	links    bool
}

// WithTheme selects the colour theme. Without it the theme is detected from the
// terminal background, falling back to DarkTheme.
func WithTheme(t Theme) Option {
	return func(c *config) { c.theme, c.hasTheme = t, true }
}

// WithWidth sets the terminal width in display columns, used for table layout.
// Zero or negative means no width limit.
func WithWidth(n int) Option {
	return func(c *config) { c.width = n }
}

// WithHyperlinks enables or disables OSC 8 hyperlinks. They are enabled by
// default.
func WithHyperlinks(on bool) Option {
	return func(c *config) { c.links = on }
}

// Session renders one Markdown stream. Write accepts arbitrarily chunked input
// and Close finishes the document; the same bytes produce the same output
// regardless of how they are split across writes.
//
// A Session is not safe for concurrent use.
type Session struct {
	scan   lineScanner
	parser *parser
	rend   *renderer
	err    error
	closed bool
}

// New creates a session writing to w.
func New(w io.Writer, opts ...Option) *Session {
	c := config{links: true}
	for _, opt := range opts {
		opt(&c)
	}
	if !c.hasTheme {
		c.theme = defaultTheme()
	}
	rend := newRenderer(newSpool(w), c.theme, c.width, c.links)
	s := &Session{rend: rend, parser: newParser(rend)}
	s.err = s.parser.begin()
	return s
}

// newTap creates a session that reports events to h instead of rendering. It
// backs the event-level tests.
func newTap(h handler) *Session {
	s := &Session{parser: newParser(h)}
	s.err = s.parser.begin()
	return s
}

// Write feeds Markdown bytes. The bytes need not end on a character, line, or
// block boundary. Writes may produce zero or more writes to the output.
func (s *Session) Write(p []byte) (int, error) {
	if s.closed {
		return 0, ErrClosed
	}
	if s.err != nil {
		return 0, s.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if err := s.scan.scan(p, s.parser.line); err != nil {
		s.err = err
		return 0, err
	}
	return len(p), nil
}

// Close finishes the document: the trailing partial line is treated as a final
// line, open structures are closed, deferred sections are emitted, and held
// output is delivered. Closing twice is a no-op.
func (s *Session) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	if s.err == nil {
		s.err = s.scan.finish(s.parser.line)
	}
	if s.err == nil {
		s.err = s.parser.finish()
	}
	if s.rend != nil {
		if err := s.rend.finish(); err != nil && s.err == nil {
			s.err = err
		}
	}
	return s.err
}

// Render writes a complete Markdown document and closes the session.
func (s *Session) Render(md string) error {
	if _, err := s.Write([]byte(md)); err != nil {
		return err
	}
	return s.Close()
}
