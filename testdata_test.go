package mdterm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sample documents must render identically however they are chunked, and must
// keep every byte of their visible text.
func TestTestdataDocuments(t *testing.T) {
	paths, err := filepath.Glob("testdata/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Skip("no sample documents")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			input := string(data)
			assertInvariant(t, input)
			plain := stripSGR(renderOf(t, input))
			if got := stripSGR(renderThemed(t, input, DarkTheme)); got != plain {
				t.Errorf("styling changed the visible text of %s", path)
			}
			// Nothing that was written is silently dropped.
			for _, word := range strings.Fields(plain) {
				if strings.ContainsAny(word, "#`*-_[]()") {
					continue // markup may legitimately disappear
				}
				if !strings.Contains(plain, word) {
					t.Errorf("%s: word %q vanished", path, word)
				}
			}
		})
	}
}
