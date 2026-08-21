//go:build unix

package mdterm

import (
	"io"
	"os"
	"testing"
	"time"
)

// The background-colour query shares standard input with the document, so a
// wait that gives up must leave nothing behind that could still read from it.
// Before this was fixed the wait abandoned a reader on standard input, and the
// first bytes of the document went to that reader instead of the parser.
func TestWaitReadableLeavesInputIntact(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	stdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = stdin }()

	// Nothing has been written, so the wait runs out its timeout.
	start := time.Now()
	ready, err := waitReadable(50 * time.Millisecond)
	if err != nil {
		t.Fatalf("waitReadable: %v", err)
	}
	if ready {
		t.Fatal("reported ready with an empty pipe")
	}
	if elapsed := time.Since(start); elapsed < 40*time.Millisecond {
		t.Errorf("returned after %v, before the timeout elapsed", elapsed)
	}

	// The document arrives only now. Every byte of it must survive.
	const doc = "# Title\n\nbody\n"
	go func() {
		w.WriteString(doc)
		w.Close()
	}()

	ready, err = waitReadable(2 * time.Second)
	if err != nil {
		t.Fatalf("waitReadable: %v", err)
	}
	if !ready {
		t.Fatal("reported not ready with a written pipe")
	}
	got, err := io.ReadAll(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != doc {
		t.Errorf("standard input was consumed by the wait\n got: %q\nwant: %q", got, doc)
	}
}

// A wait that finds bytes already buffered returns at once rather than sitting
// out its timeout.
func TestWaitReadableReturnsWhenReady(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	stdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = stdin }()

	if _, err := w.WriteString("\x1b]11;rgb:1c1c/1c1c/1c1c\x07"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	ready, err := waitReadable(5 * time.Second)
	if err != nil {
		t.Fatalf("waitReadable: %v", err)
	}
	if !ready {
		t.Fatal("reported not ready with a written pipe")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("waited %v for bytes that were already there", elapsed)
	}
}
