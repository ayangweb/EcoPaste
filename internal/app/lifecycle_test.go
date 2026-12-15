package app

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestApplicationNativeCleanupWaitsUntilAfterGraphDisposal(t *testing.T) {
	owner := core.NewRoot(core.RootOptions{})
	application := new(Application)
	var closed []string
	for _, name := range []string{"notices", "permissions", "hotkeys"} {
		application.nativeCleanup = append(application.nativeCleanup, func() {
			if !owner.Disposed() {
				t.Errorf("%s closed before the graph was disposed", name)
			}
			closed = append(closed, name)
		})
	}
	owner.Quitting()
	owner.Dispose()
	if len(closed) != 0 {
		t.Fatal("graph shutdown ran native finalizers")
	}
	application.Close()
	if !slices.Equal(closed, []string{"notices", "permissions", "hotkeys"}) {
		t.Fatalf("native cleanup order = %v", closed)
	}
}

func TestApplicationNativeCleanupClosesOnceEvenWhenReentered(t *testing.T) {
	application := new(Application)
	closed := 0
	application.nativeCleanup = []func(){
		func() {
			closed++
			application.Close()
		},
		func() { closed++ },
	}
	application.Close()
	application.Close()
	if closed != 2 || len(application.nativeCleanup) != 0 {
		t.Fatalf("native cleanup count = %d, pending = %d", closed, len(application.nativeCleanup))
	}
}
