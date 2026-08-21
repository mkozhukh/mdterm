//go:build unix

package mdterm

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// waitReadable reports whether standard input has bytes ready within the
// timeout. Waiting before the read, rather than timing the read out around it,
// is what keeps the terminal query from leaving a reader behind: a read that is
// only issued once bytes are known to be waiting cannot block, so nothing
// outlives the query to consume the document that follows (spec §18.1).
func waitReadable(timeout time.Duration) (bool, error) {
	fd := int32(os.Stdin.Fd())
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false, nil
		}
		fds := []unix.PollFd{{Fd: fd, Events: unix.POLLIN}}
		n, err := unix.Poll(fds, int(remaining.Milliseconds()))
		if err == unix.EINTR {
			// A signal interrupted the wait; what is left of the timeout stands.
			continue
		}
		if err != nil {
			return false, err
		}
		return n > 0, nil
	}
}
