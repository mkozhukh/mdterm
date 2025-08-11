// +build windows

package mdterm

import (
	"fmt"
)

// isTerminal checks if stdout is a terminal (Windows version)
func isTerminal() bool {
	// Simple check for Windows - could be enhanced with Windows API calls
	return false
}

// terminalState holds the terminal state for restoration
type terminalState struct {
	// empty for Windows
}

// makeRaw is a stub for Windows
func makeRaw() (*terminalState, error) {
	return nil, fmt.Errorf("terminal raw mode not supported on Windows")
}

// restore is a stub for Windows
func restore(state *terminalState) error {
	return nil
}