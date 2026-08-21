// Command mdterm renders Markdown from standard input, or from its arguments,
// as styled terminal output.
//
// It is the command-line adapter of the renderer: the pacing and the closing
// safety reset live here rather than in the Markdown pipeline (spec §3.2).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mkozhukh/mdterm"
)

// chunkSize is how much of the input one paced write carries.
const chunkSize = 64

func main() {
	width := flag.Int("width", -1, "terminal width in columns; -1 detects it, 0 means no limit")
	theme := flag.String("theme", "auto", "colour theme: auto, dark, light, or plain")
	links := flag.Bool("links", true, "emit OSC 8 hyperlinks")
	pace := flag.Duration("pace", 0, "pause between input chunks, to watch a document stream in")
	flag.Usage = usage
	flag.Parse()

	// Whatever happens, leave the terminal with no attributes set (spec §18.1).
	defer fmt.Print(mdterm.ColorReset)

	opts := []mdterm.Option{
		mdterm.WithWidth(resolveWidth(*width)),
		mdterm.WithHyperlinks(*links),
	}
	if t, ok := resolveTheme(*theme); ok {
		opts = append(opts, mdterm.WithTheme(t))
	} else if *theme != "auto" {
		fail(fmt.Errorf("unknown theme %q", *theme))
	}

	s := mdterm.New(os.Stdout, opts...)
	var err error
	if args := flag.Args(); len(args) > 0 {
		err = copyPaced(s, strings.NewReader(strings.Join(args, " ")), *pace)
	} else {
		err = copyPaced(s, os.Stdin, *pace)
	}
	if err != nil {
		s.Close()
		fail(err)
	}
	if err := s.Close(); err != nil {
		fail(err)
	}
}

// copyPaced feeds r to the session, optionally pausing between chunks so the
// incremental rendering is visible.
func copyPaced(w io.Writer, r io.Reader, pace time.Duration) error {
	if pace <= 0 {
		_, err := io.Copy(w, r)
		return err
	}
	buf := make([]byte, chunkSize)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			time.Sleep(pace)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func resolveWidth(w int) int {
	if w < 0 {
		return mdterm.TerminalWidth()
	}
	return w
}

func resolveTheme(name string) (mdterm.Theme, bool) {
	switch name {
	case "dark":
		return mdterm.DarkTheme, true
	case "light":
		return mdterm.LightTheme, true
	case "plain":
		return mdterm.PlainTheme, true
	}
	return mdterm.Theme{}, false
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: mdterm [flags] [markdown ...]")
	fmt.Fprintln(os.Stderr, "\nWith no arguments, Markdown is read from standard input.")
	fmt.Fprintln(os.Stderr, "\nFlags:")
	flag.PrintDefaults()
}

func fail(err error) {
	fmt.Print(mdterm.ColorReset)
	fmt.Fprintln(os.Stderr, "mdterm:", err)
	os.Exit(1)
}
