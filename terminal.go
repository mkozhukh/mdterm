// +build !windows

package mdterm

import (
	"os"
	
	"golang.org/x/term"
)

// isTerminal checks if stdout is a terminal
func isTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

// terminalState holds the terminal state for restoration
type terminalState struct {
	state *term.State
}

// makeRaw puts the terminal into raw mode and returns the previous state
func makeRaw() (*terminalState, error) {
	fd := int(os.Stdin.Fd())
	
	// Save current state and make raw
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	
	return &terminalState{state: oldState}, nil
}

// restore restores the terminal to a previous state
func restore(state *terminalState) error {
	if state == nil || state.state == nil {
		return nil
	}
	fd := int(os.Stdin.Fd())
	return term.Restore(fd, state.state)
}