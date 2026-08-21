package mdterm

import (
	"strings"
	"testing"
)

// collect feeds writes to a scanner and returns the lines it yields, marking the
// final line produced by finish with a leading marker.
func collect(t *testing.T, writes ...string) []string {
	t.Helper()
	var s lineScanner
	var out []string
	for _, w := range writes {
		if err := s.scan([]byte(w), func(line []byte) error {
			out = append(out, string(line))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.finish(func(line []byte) error {
		out = append(out, "|"+string(line))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLineEndings(t *testing.T) {
	tests := []struct {
		name   string
		writes []string
		want   []string
	}{
		{"lf", []string{"a\nb\n"}, []string{"a", "b"}},
		{"crlf", []string{"a\r\nb\r\n"}, []string{"a", "b"}},
		{"cr", []string{"a\rb\r"}, []string{"a", "|b"}},
		{"mixed", []string{"a\nb\r\nc\rd\n"}, []string{"a", "b", "c", "d"}},
		{"blank lines", []string{"a\n\n\nb\n"}, []string{"a", "", "", "b"}},
		{"trailing partial", []string{"a\nbc"}, []string{"a", "|bc"}},
		{"partial only", []string{"abc"}, []string{"|abc"}},
		{"empty", []string{""}, nil},
		{"crlf split across writes", []string{"a\r", "\nb\n"}, []string{"a", "b"}},
		{"cr then text", []string{"a\r", "b\n"}, []string{"a", "b"}},
		{"cr at end of input", []string{"a\r"}, []string{"|a"}},
		{"byte at a time", []string{"a", "\r", "\n", "b", "\n"}, []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := collect(t, tt.writes...)
			if strings.Join(got, "\x00") != strings.Join(tt.want, "\x00") {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// A CR ending a write is held back, since the next write may start with LF.
func TestTrailingCRIsHeld(t *testing.T) {
	var s lineScanner
	var lines []string
	keep := func(line []byte) error {
		lines = append(lines, string(line))
		return nil
	}
	if err := s.scan([]byte("a\r"), keep); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected the CR to be held, got %q", lines)
	}
	if !s.pending() {
		t.Error("scanner should report pending input")
	}
	if err := s.scan([]byte("\nb"), keep); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0] != "a" {
		t.Fatalf("got %q, want [a]", lines)
	}
}

// Consumed input must not stay resident (spec §6.3).
func TestScannerReclaimsInput(t *testing.T) {
	var s lineScanner
	line := strings.Repeat("x", 200) + "\n"
	for i := 0; i < 5000; i++ {
		if err := s.scan([]byte(line), func([]byte) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if got := cap(s.buf); got > 4*len(line) {
		t.Errorf("scanner retained %d bytes after 1MB of complete lines", got)
	}
}
