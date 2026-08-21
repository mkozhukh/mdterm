package mdterm

import (
	"errors"
	"strings"
	"testing"
)

func TestSpoolHoldsPartialLine(t *testing.T) {
	var sink sinkRecorder
	sp := newSpool(&sink)
	for _, s := range []string{"a", "b", "c"} {
		if err := sp.writeString(s); err != nil {
			t.Fatal(err)
		}
	}
	if len(sink.chunks) != 0 {
		t.Fatalf("partial line was delivered early: %q", sink.chunks)
	}
	if err := sp.writeString("d\ne"); err != nil {
		t.Fatal(err)
	}
	if len(sink.chunks) != 1 || sink.chunks[0] != "abcd\n" {
		t.Fatalf("got %q, want one chunk of abcd\\n", sink.chunks)
	}
	if err := sp.flush(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, "|"); got != "abcd\n|e" {
		t.Errorf("got %q", got)
	}
}

// The spool flushes when full even without a newline, so a line longer than the
// spool cannot grow it without bound.
func TestSpoolFlushesWhenFull(t *testing.T) {
	var sink sinkRecorder
	sp := newSpool(&sink)
	chunk := strings.Repeat("y", spoolMax/2)
	for i := 0; i < 6; i++ {
		if err := sp.writeString(chunk); err != nil {
			t.Fatal(err)
		}
		if len(sp.buf) > spoolMax {
			t.Fatalf("spool grew to %d bytes", len(sp.buf))
		}
	}
	if err := sp.flush(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sink.chunks, ""); got != strings.Repeat(chunk, 6) {
		t.Errorf("spool lost or reordered bytes: %d out, %d in", len(got), 6*len(chunk))
	}
}

// An oversized write bypasses the spool, after the held prefix is delivered.
func TestSpoolOversizedWrite(t *testing.T) {
	var sink sinkRecorder
	sp := newSpool(&sink)
	if err := sp.writeString("head "); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("z", spoolMax+1)
	if err := sp.write([]byte(big)); err != nil {
		t.Fatal(err)
	}
	if len(sink.chunks) != 2 || sink.chunks[0] != "head " || sink.chunks[1] != big {
		t.Fatalf("got %d chunks with lengths %d/%d", len(sink.chunks), len(sink.chunks[0]), len(sink.chunks[len(sink.chunks)-1]))
	}
}

func TestSpoolLatchesError(t *testing.T) {
	sinkErr := errors.New("gone")
	sp := newSpool(&failWriter{err: sinkErr})
	if err := sp.writeString("x\n"); !errors.Is(err, sinkErr) {
		t.Fatalf("got %v", err)
	}
	if err := sp.writeString("y\n"); !errors.Is(err, sinkErr) {
		t.Errorf("error was not latched: %v", err)
	}
	if err := sp.flush(); !errors.Is(err, sinkErr) {
		t.Errorf("flush after failure: %v", err)
	}
}
