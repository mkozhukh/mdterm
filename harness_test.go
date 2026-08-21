package mdterm

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// recorder is a handler that logs the event stream in a comparable form and
// checks that blocks and spans stay balanced. It copies every payload, since
// event payloads are only valid during the call (spec §7).
type recorder struct {
	log    []string
	blocks []blockKind
	spans  []spanKind
	t      *testing.T
}

func (r *recorder) enterBlock(k blockKind, d *blockDetail) error {
	r.blocks = append(r.blocks, k)
	if s := detailString(d); s != "" {
		r.log = append(r.log, fmt.Sprintf("+%s(%s)", k, s))
	} else {
		r.log = append(r.log, "+"+k.String())
	}
	return nil
}

func (r *recorder) leaveBlock(k blockKind) error {
	n := len(r.blocks)
	if n == 0 {
		r.t.Fatalf("leaveBlock(%s) with no open block", k)
	} else if r.blocks[n-1] != k {
		r.t.Fatalf("leaveBlock(%s) closes %s", k, r.blocks[n-1])
	} else {
		r.blocks = r.blocks[:n-1]
	}
	r.log = append(r.log, "-"+k.String())
	return nil
}

func (r *recorder) enterSpan(k spanKind, d *spanDetail) error {
	r.spans = append(r.spans, k)
	if s := spanDetailString(d); s != "" {
		r.log = append(r.log, fmt.Sprintf("+%s(%s)", k, s))
	} else {
		r.log = append(r.log, "+"+k.String())
	}
	return nil
}

func (r *recorder) leaveSpan(k spanKind) error {
	n := len(r.spans)
	if n == 0 {
		r.t.Fatalf("leaveSpan(%s) with no open span", k)
	} else if r.spans[n-1] != k {
		r.t.Fatalf("leaveSpan(%s) closes %s", k, r.spans[n-1])
	} else {
		r.spans = r.spans[:n-1]
	}
	r.log = append(r.log, "-"+k.String())
	return nil
}

func (r *recorder) text(k textKind, b []byte) error {
	r.log = append(r.log, fmt.Sprintf("%s(%q)", k, string(b)))
	return nil
}

func spanDetailString(d *spanDetail) string {
	if d == nil {
		return ""
	}
	var parts []string
	if d.Dest != "" {
		parts = append(parts, "dest="+d.Dest)
	}
	if d.Title != "" {
		parts = append(parts, "title="+d.Title)
	}
	if d.Label != "" {
		parts = append(parts, "label="+d.Label)
	}
	if d.Autolink {
		parts = append(parts, "auto")
	}
	return strings.Join(parts, ",")
}

func detailString(d *blockDetail) string {
	if d == nil {
		return ""
	}
	var parts []string
	if d.Level != 0 {
		parts = append(parts, fmt.Sprintf("level=%d", d.Level))
	}
	if d.FenceChar != 0 {
		parts = append(parts, fmt.Sprintf("fence=%c", d.FenceChar))
	}
	if d.Info != "" {
		parts = append(parts, "info="+d.Info)
	}
	if d.Lang != "" {
		parts = append(parts, "lang="+d.Lang)
	}
	if d.Marker != 0 {
		parts = append(parts, fmt.Sprintf("marker=%c", d.Marker))
	}
	if d.Start != 0 {
		parts = append(parts, fmt.Sprintf("start=%d", d.Start))
	}
	if d.Loose {
		parts = append(parts, "loose")
	}
	if d.Task {
		if d.Checked {
			parts = append(parts, "task=x")
		} else {
			parts = append(parts, "task")
		}
	}
	if d.Align != alignNone {
		parts = append(parts, "align="+d.Align.String())
	}
	if d.Admon != "" {
		parts = append(parts, "admon="+d.Admon)
	}
	if d.Label != "" {
		parts = append(parts, "label="+d.Label)
	}
	return strings.Join(parts, ",")
}

// chunking splits an input into writes.
type chunking struct {
	name  string
	parts []string
}

// chunkings returns the ways an input is replayed by the invariance tests:
// one write, one line per write, a few fixed sizes, and one byte per write.
func chunkings(s string) []chunking {
	out := []chunking{{name: "whole", parts: []string{s}}}

	var lines []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	out = append(out, chunking{name: "line", parts: lines})

	for _, n := range []int{1, 2, 3, 7, 64} {
		var parts []string
		src := out[0].parts[0]
		for len(src) > n {
			parts = append(parts, src[:n])
			src = src[n:]
		}
		if len(src) > 0 {
			parts = append(parts, src)
		}
		name := fmt.Sprintf("fixed%d", n)
		if n == 1 {
			name = "byte"
		}
		out = append(out, chunking{name: name, parts: parts})
	}
	return out
}

// render runs one chunking through a rendering session and returns the output.
func render(t *testing.T, c chunking) string {
	t.Helper()
	var buf bytes.Buffer
	s := New(&buf, WithTheme(PlainTheme))
	for _, part := range c.parts {
		n, err := s.Write([]byte(part))
		if err != nil {
			t.Fatalf("%s: write %q: %v", c.name, part, err)
		}
		if n != len(part) {
			t.Fatalf("%s: write %q: wrote %d of %d bytes", c.name, part, n, len(part))
		}
	}
	if err := s.Close(); err != nil {
		t.Fatalf("%s: close: %v", c.name, err)
	}
	return buf.String()
}

// renderThemed renders a whole input with a specific theme.
func renderThemed(t *testing.T, input string, theme Theme) string {
	t.Helper()
	var buf bytes.Buffer
	s := New(&buf, WithTheme(theme))
	if err := s.Render(input); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

// events runs one chunking through an event-recording session.
func events(t *testing.T, c chunking) []string {
	t.Helper()
	r := &recorder{t: t}
	s := newTap(r)
	for _, part := range c.parts {
		if _, err := s.Write([]byte(part)); err != nil {
			t.Fatalf("%s: write %q: %v", c.name, part, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatalf("%s: close: %v", c.name, err)
	}
	if len(r.blocks) != 0 {
		t.Fatalf("%s: %d blocks left open", c.name, len(r.blocks))
	}
	if len(r.spans) != 0 {
		t.Fatalf("%s: %d spans left open", c.name, len(r.spans))
	}
	return r.log
}

// assertInvariant checks that an input produces the same events and the same
// rendered bytes however it is split across writes (spec §6.2).
func assertInvariant(t *testing.T, input string) {
	t.Helper()
	all := chunkings(input)
	wantEvents := events(t, all[0])
	wantOutput := render(t, all[0])
	for _, c := range all[1:] {
		if got := events(t, c); !equalLogs(got, wantEvents) {
			t.Errorf("events differ for chunking %q\n whole: %s\n%6s: %s",
				c.name, strings.Join(wantEvents, " "), c.name, strings.Join(got, " "))
		}
		if got := render(t, c); got != wantOutput {
			t.Errorf("output differs for chunking %q\n whole: %q\n%6s: %q",
				c.name, wantOutput, c.name, got)
		}
	}
}

func equalLogs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// eventsOf is a shorthand for the event log of a single-write session.
func eventsOf(t *testing.T, input string) []string {
	t.Helper()
	return events(t, chunking{name: "whole", parts: []string{input}})
}

// renderOf is a shorthand for the rendered output of a single-write session.
func renderOf(t *testing.T, input string) string {
	t.Helper()
	return render(t, chunking{name: "whole", parts: []string{input}})
}
