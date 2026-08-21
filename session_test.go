package mdterm

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// Empty input opens and closes only the document (spec §19.1).
func TestEmptyInput(t *testing.T) {
	got := eventsOf(t, "")
	want := []string{"+document", "-document"}
	if !equalLogs(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if out := renderOf(t, ""); out != "" {
		t.Errorf("empty input produced %q", out)
	}
}

// The document is open even if nothing is ever written.
func TestCloseWithoutWrite(t *testing.T) {
	r := &recorder{t: t}
	s := newTap(r)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !equalLogs(r.log, []string{"+document", "-document"}) {
		t.Errorf("got %v", r.log)
	}
	if err := s.Close(); err != nil {
		t.Errorf("second close: %v", err)
	}
}

// A trailing line without an ending is rendered during close (spec §19.1).
func TestTrailingUnterminatedLine(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, WithTheme(PlainTheme))
	if _, err := s.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("partial line produced output before close: %q", buf.String())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "hello") {
		t.Errorf("trailing line missing from %q", buf.String())
	}
}

// A CRLF split across writes is one line ending (spec §19.1).
func TestCRLFAcrossWrites(t *testing.T) {
	split := events(t, chunking{name: "split", parts: []string{"a\r", "\nb\n"}})
	joined := eventsOf(t, "a\nb\n")
	if !equalLogs(split, joined) {
		t.Errorf("split CRLF gave %v, want %v", split, joined)
	}
}

func TestChunkInvariance(t *testing.T) {
	inputs := []string{
		"",
		"\n",
		"one line\n",
		"no trailing newline",
		"a\nb\nc\n",
		"crlf\r\nlines\r\n",
		"mixed\nendings\r\nhere\rand\n",
		"blank\n\nseparated\n\n\nlines\n",
		strings.Repeat("a long line of prose that keeps going and going ", 40) + "\n",
		"unicode: héllo wörld ✅ 日本語\n",
		"null\x00byte\n",
	}
	for _, in := range inputs {
		name := in
		if len(name) > 24 {
			name = name[:24] + "..."
		}
		t.Run(name, func(t *testing.T) { assertInvariant(t, in) })
	}
}

// Zero-length writes are a successful no-op (spec §4.2).
func TestZeroLengthWrite(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, WithTheme(PlainTheme))
	n, err := s.Write(nil)
	if n != 0 || err != nil {
		t.Errorf("got (%d, %v), want (0, nil)", n, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWriteAfterClose(t *testing.T) {
	var buf bytes.Buffer
	s := New(&buf, WithTheme(PlainTheme))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v, want ErrClosed", err)
	}
}

// failWriter fails every write after the first n bytes.
type failWriter struct {
	budget int
	err    error
}

func (w *failWriter) Write(p []byte) (int, error) {
	if w.budget <= 0 {
		return 0, w.err
	}
	w.budget -= len(p)
	return len(p), nil
}

// A failing sink is latched: no further output, and cleanup stays safe (§4.4).
func TestSinkFailureIsLatched(t *testing.T) {
	sinkErr := errors.New("sink is gone")
	w := &failWriter{err: sinkErr}
	s := New(w, WithTheme(PlainTheme))
	// The first rendered newline is what reaches the sink.
	if _, err := s.Write([]byte("# line one\n# line two\n")); !errors.Is(err, sinkErr) {
		t.Fatalf("got %v, want the sink error", err)
	}
	if _, err := s.Write([]byte("line three\n")); !errors.Is(err, sinkErr) {
		t.Errorf("write after failure: got %v, want the sink error", err)
	}
	if err := s.Close(); !errors.Is(err, sinkErr) {
		t.Errorf("close after failure: got %v, want the sink error", err)
	}
}

// sinkRecorder records the exact chunk boundaries the sink observes.
type sinkRecorder struct {
	chunks []string
}

func (s *sinkRecorder) Write(p []byte) (int, error) {
	s.chunks = append(s.chunks, string(p))
	return len(p), nil
}

// Output is coalesced up to the last rendered newline, and the final partial
// line is delivered at close (spec §11.3, §19.3).
func TestOutputCoalescing(t *testing.T) {
	var sink sinkRecorder
	s := New(&sink, WithTheme(PlainTheme))
	// One heading split across four writes reaches the sink as one chunk.
	for _, part := range []string{"# alpha", " beta", " gam", "ma\n"} {
		if _, err := s.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if len(sink.chunks) != 1 || sink.chunks[0] != "alpha beta gamma\n" {
		t.Errorf("expected one coalesced chunk, got %q", sink.chunks)
	}
	// A trailing paragraph line is only complete at close.
	if _, err := s.Write([]byte("delta")); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != "alpha beta gamma\n\ndelta\n" {
		t.Errorf("got %q", got)
	}
}

// A very long rendered line is delivered without waiting for close.
func TestOversizedLineIsFlushed(t *testing.T) {
	var sink sinkRecorder
	s := New(&sink, WithTheme(PlainTheme))
	long := strings.Repeat("x", spoolMax*3)
	if _, err := s.Write([]byte("# " + long + "\n")); err != nil {
		t.Fatal(err)
	}
	if len(sink.chunks) == 0 {
		t.Error("an oversized rendered line was held in the spool")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != long+"\n" {
		t.Errorf("oversized line was corrupted: %d bytes out for %d in", len(got), len(long))
	}
}
