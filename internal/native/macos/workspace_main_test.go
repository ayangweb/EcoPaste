//go:build darwin

package macos

import (
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestOnMainRunsNestedWorkBeforeReturning(t *testing.T) {
	onMain(func() {
		called := false
		onMain(func() { called = true })
		if !called {
			t.Error("nested main-thread work did not run synchronously")
		}
	})
}

func TestDispatchOnMainPublishesCompletedWork(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		type result struct {
			value int
			main  bool
		}
		returned := make(chan result, 1)
		captured := new(int)
		*captured = 40
		go func() {
			var completed result
			dispatchOnMain(func() {
				completed.main = objc.Send[bool](objc.ID(class("NSThread")), sel("isMainThread"))
				onMain(func() { completed.value = *captured + 2 })
			})
			returned <- completed
		}()
		runtime.GC()
		deadline := time.Now().Add(2 * time.Second)
		loop := objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop"))
		for time.Now().Before(deadline) {
			select {
			case completed := <-returned:
				if !completed.main || completed.value != 42 {
					t.Errorf("main dispatch returned before its nested work completed: %+v", completed)
				}
				return
			default:
			}
			until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.01)
			loop.Send(sel("runUntilDate:"), until)
		}
		t.Error("main dispatch did not complete while the native run loop was running")
	})
}
