package mdterm

import (
	"os"

	"golang.org/x/term"
)

// isTerminal reports whether stdout is a terminal.
func isTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

// isTerminalIn reports whether stdin is a terminal. A terminal query writes to
// stdout but reads its answer from stdin, so the two are checked separately:
// stdin is where a document arrives when it is not a terminal, and nothing may
// be consumed from there.
func isTerminalIn() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// TerminalWidth reports the width of the terminal attached to standard output,
// in display columns. It returns zero when standard output is not a terminal or
// its size cannot be read, which the session treats as no width limit.
func TerminalWidth() int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		return 0
	}
	return w
}

// terminalState holds the terminal state for restoration.
type terminalState struct {
	state *term.State
}

// makeRaw puts the terminal into raw mode and returns the previous state.
func makeRaw() (*terminalState, error) {
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return nil, err
	}
	return &terminalState{state: oldState}, nil
}

// restore returns the terminal to a previous state.
func restore(state *terminalState) error {
	if state == nil || state.state == nil {
		return nil
	}
	return term.Restore(int(os.Stdin.Fd()), state.state)
}
