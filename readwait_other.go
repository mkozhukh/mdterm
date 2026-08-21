//go:build !unix

package mdterm

import (
	"errors"
	"time"
)

// waitReadable has no implementation off unix, where standard input cannot be
// polled for readability without a reader that may outlive the wait. Reporting
// the gap rather than risking that reader means the background-colour query is
// skipped and the default theme is used (spec §15).
func waitReadable(time.Duration) (bool, error) {
	return false, errors.New("mdterm: standard input cannot be polled on this platform")
}
