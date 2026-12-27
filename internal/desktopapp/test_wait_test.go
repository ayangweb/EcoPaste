//go:build windows || linux

package desktopapp

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

const testWaitTimeout = 2 * time.Second

// waitSignal waits for a shell callback notification while pumping the
// nsgotest app loop, so callbacks posted back to the UI can run before the
// channel is checked again.
func waitSignal[T any](t *testing.T, app *nsgotest.App, ch <-chan T) T {
	t.Helper()
	var value T
	app.WaitUntil(testWaitTimeout, func() bool {
		select {
		case value = <-ch:
			return true
		default:
			return false
		}
	})
	return value
}
