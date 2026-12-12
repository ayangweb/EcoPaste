package app

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPermissionResetWorkerLeavesGraphFreeAndPreservesIdentity(t *testing.T) {
	type invocation struct {
		permission core.Permission
		bundleID   string
	}
	started := make(chan invocation, 1)
	release := make(chan struct{})
	var released sync.Once
	unblock := func() { released.Do(func() { close(release) }) }
	var timedOut atomic.Bool
	watchdog := time.AfterFunc(2*time.Second, func() {
		timedOut.Store(true)
		unblock()
	})
	defer watchdog.Stop()
	defer unblock()
	failure := errors.New("reset failed")
	var owner *core.Scope
	var calls, graphProgress int
	var result error
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		owner = cx
		reset := newPermissionReset(cx, func(_ context.Context, p core.Permission, bundleID string) error {
			started <- invocation{permission: p, bundleID: bundleID}
			<-release
			return failure
		})
		reset(core.PermissionFullDiskAccess, func(err error) { result, calls = err, calls+1 })
	})
	if timedOut.Load() {
		t.Fatal("blocking reset held the graph until the watchdog released it")
	}
	owner.Post(func() { graphProgress++ })
	app.WaitUntil(time.Second, func() bool { return len(started) != 0 && graphProgress == 1 })
	got := <-started
	if got.permission != core.PermissionFullDiskAccess || got.bundleID != core.App().ID {
		t.Fatalf("reset invocation = %+v, current bundle %q", got, core.App().ID)
	}
	if calls != 0 {
		t.Fatalf("blocked reset completed %d times", calls)
	}
	unblock()
	app.WaitUntil(time.Second, func() bool { return calls == 1 })
	if !errors.Is(result, failure) {
		t.Fatalf("worker result = %v", result)
	}
}

func TestPermissionResetWorkerWaitsForCanceledProcessToExit(t *testing.T) {
	firstStarted := make(chan struct{})
	firstCanceled := make(chan struct{})
	firstExited := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondStarted := make(chan struct{})
	var released sync.Once
	unblock := func() { released.Do(func() { close(releaseFirst) }) }
	defer unblock()
	var active atomic.Int32
	var overlapped atomic.Bool
	var owner *core.Scope
	var reset func(core.Permission, func(error)) func()
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		owner = cx
		reset = newPermissionReset(cx, func(ctx context.Context, p core.Permission, _ string) error {
			if active.Add(1) != 1 {
				overlapped.Store(true)
			}
			defer active.Add(-1)
			if p == core.PermissionAccessibility {
				close(firstStarted)
				<-ctx.Done()
				close(firstCanceled)
				<-releaseFirst
				close(firstExited)
				return ctx.Err()
			}
			close(secondStarted)
			return nil
		})
	})
	var cancelFirst func()
	var firstResult, secondResult error
	var completions int
	owner.Post(func() {
		cancelFirst = reset(core.PermissionAccessibility, func(err error) {
			firstResult, completions = err, completions+1
		})
	})
	app.WaitUntil(time.Second, func() bool { return permissionWorkerSignaled(firstStarted) })
	cancelFirst()
	app.WaitUntil(time.Second, func() bool { return permissionWorkerSignaled(firstCanceled) })
	owner.Post(func() {
		reset(core.PermissionFullDiskAccess, func(err error) {
			secondResult, completions = err, completions+1
		})
	})
	app.Settle()
	select {
	case <-secondStarted:
		t.Fatal("replacement reset started before the canceled process exited")
	case <-time.After(40 * time.Millisecond):
	}
	unblock()
	app.WaitUntil(time.Second, func() bool { return completions == 2 })
	if !permissionWorkerSignaled(firstExited) || !permissionWorkerSignaled(secondStarted) || overlapped.Load() {
		t.Fatal("reset workers overlapped or failed to finish in sequence")
	}
	if !errors.Is(firstResult, context.Canceled) || secondResult != nil {
		t.Fatalf("first result %v, replacement result %v", firstResult, secondResult)
	}
}

func TestPermissionResetWorkerDisposalCancelsAndDropsCallback(t *testing.T) {
	started := make(chan struct{})
	finished := make(chan struct{})
	var shown *core.Signal[bool]
	var calls int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(owner *core.Scope) core.Node {
			reset := newPermissionReset(owner, func(ctx context.Context, _ core.Permission, _ string) error {
				close(started)
				<-ctx.Done()
				defer close(finished)
				return ctx.Err()
			})
			reset(core.PermissionAccessibility, func(error) { calls++ })
			return core.View{}
		}}
	})
	app.WaitUntil(time.Second, func() bool { return permissionWorkerSignaled(started) })
	shown.Set(false)
	app.WaitUntil(time.Second, func() bool { return permissionWorkerSignaled(finished) })
	quietUntil := time.Now().Add(40 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool { return calls != 0 || time.Now().After(quietUntil) })
	if calls != 0 {
		t.Fatalf("disposed owner received %d callbacks", calls)
	}
}

func permissionWorkerSignaled(signal <-chan struct{}) bool {
	select {
	case <-signal:
		return true
	default:
		return false
	}
}
