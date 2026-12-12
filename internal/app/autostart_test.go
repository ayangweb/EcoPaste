package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

type autostartFixture struct {
	service *autostartService
	app     *core.Scope
	posts   chan func()
	calls   []string
	enabled bool
}

func newAutostartFixture(t *testing.T) *autostartFixture {
	t.Helper()
	f := &autostartFixture{posts: make(chan func(), 32)}
	f.app = core.NewRoot(core.RootOptions{Post: func(fn func()) { f.posts <- fn }})
	t.Cleanup(f.app.Dispose)
	f.service = newAutostart(f.app)
	f.service.query = func(_ *core.Scope, done func(bool)) {
		f.calls = append(f.calls, "query")
		done(f.enabled)
	}
	f.service.set = func(_ *core.Scope, enabled bool) {
		if enabled {
			f.calls = append(f.calls, "enable")
		} else {
			f.calls = append(f.calls, "disable")
		}
		f.enabled = enabled
	}
	return f
}

func (f *autostartFixture) wait(t *testing.T, result <-chan error) error {
	t.Helper()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case err := <-result:
			f.drain()
			return err
		case post := <-f.posts:
			post()
		case <-timer.C:
			t.Fatal("autostart worker did not finish")
		}
	}
}

func (f *autostartFixture) drain() {
	for {
		select {
		case post := <-f.posts:
			post()
		default:
			return
		}
	}
}

func autostartWorker(work func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- work() }()
	return done
}

func TestAutostartVerifiesSystemStateBeforeSaving(t *testing.T) {
	for _, test := range []struct {
		name    string
		current bool
		desired bool
		want    []string
	}{
		{"enable", false, true, []string{"query", "enable", "query", "save"}},
		{"already enabled", true, true, []string{"query", "save"}},
		{"disable", true, false, []string{"disable", "query", "save"}},
		{"disable pending or absent", false, false, []string{"disable", "query", "save"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newAutostartFixture(t)
			f.enabled = test.current
			if err := f.wait(t, autostartWorker(func() error {
				return f.service.applySetting(test.desired, func() error {
					f.service.app.Post(func() { f.calls = append(f.calls, "save") })
					return nil
				})
			})); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.calls, test.want) {
				t.Fatalf("calls = %v, want %v", f.calls, test.want)
			}
		})
	}
}

func TestAutostartRejectsUnchangedStateWithoutSaving(t *testing.T) {
	for _, desired := range []bool{false, true} {
		f := newAutostartFixture(t)
		f.enabled = !desired
		f.service.set = func(*core.Scope, bool) {}
		saved := false
		err := f.wait(t, autostartWorker(func() error {
			return f.service.applySetting(desired, func() error { saved = true; return nil })
		}))
		if err == nil || saved {
			t.Fatalf("desired %t: error = %v, saved = %t", desired, err, saved)
		}
	}
}

func TestAutostartSerializesPersistenceAndReadsLatestStoredValue(t *testing.T) {
	f := newAutostartFixture(t)
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	committing := make(chan struct{})
	release := make(chan struct{})
	first := autostartWorker(func() error {
		return f.service.applySetting(true, func() error {
			close(committing)
			<-release
			_, err := store.Update(map[string]any{"general": map[string]any{"autoStart": true}})
			return err
		})
	})
	select {
	case post := <-f.posts:
		post()
	case <-time.After(time.Second):
		t.Fatal("first request did not reach the graph")
	}
	select {
	case <-committing:
	case <-time.After(time.Second):
		t.Fatal("first request did not start persistence")
	}
	if len(f.service.gate) != 1 {
		t.Fatal("request released the gate before its settings write finished")
	}
	queried := make(chan struct{}, 1)
	f.service.query = func(_ *core.Scope, done func(bool)) {
		queried <- struct{}{}
		done(f.enabled)
	}
	second := autostartWorker(func() error { return f.service.syncStored(f.service.ctx, store) })
	f.drain()
	select {
	case <-queried:
		t.Fatal("next request entered before the previous settings write finished")
	case <-second:
		t.Fatal("next request finished while the settings write was blocked")
	default:
	}
	close(release)
	if err := f.wait(t, first); err != nil {
		t.Fatal(err)
	}
	if err := f.wait(t, second); err != nil {
		t.Fatal(err)
	}
	if !f.enabled || !store.Snapshot().General.AutoStart {
		t.Fatal("startup/backup synchronization replayed the value from before persistence")
	}
}

func TestAutostartTimeoutAndLateReplyDoNotChangeSystemOrSettings(t *testing.T) {
	f := newAutostartFixture(t)
	f.service.timeout = 20 * time.Millisecond
	var reply func(bool)
	var requestOwner *core.Scope
	f.service.query = func(owner *core.Scope, done func(bool)) {
		requestOwner, reply = owner, done
	}
	saved := false
	err := f.wait(t, autostartWorker(func() error {
		return f.service.applySetting(true, func() error { saved = true; return nil })
	}))
	if !errors.Is(err, context.DeadlineExceeded) || reply == nil {
		t.Fatalf("request = %v, reply = %v", err, reply != nil)
	}
	if !requestOwner.Disposed() {
		t.Fatal("timed out request retained its owner")
	}
	f.app.Run(func() { reply(false); reply(true) })
	if len(f.calls) != 0 || saved {
		t.Fatalf("late reply changed system/settings: calls = %v, saved = %t", f.calls, saved)
	}
	f.service.query = func(_ *core.Scope, done func(bool)) { done(f.enabled) }
	if err := f.wait(t, autostartWorker(func() error { return f.service.applySetting(true, nil) })); err != nil {
		t.Fatalf("timed out request retained the gate: %v", err)
	}
}

func TestAutostartDuplicateRepliesAndCanceledWaiter(t *testing.T) {
	f := newAutostartFixture(t)
	f.service.query = func(_ *core.Scope, done func(bool)) {
		done(f.enabled)
		done(f.enabled)
	}
	if err := f.wait(t, autostartWorker(func() error { return f.service.applySetting(true, nil) })); err != nil {
		t.Fatal(err)
	}
	f.service.gate <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := f.wait(t, autostartWorker(func() error { return f.service.apply(ctx, func() bool { return false }, nil) }))
	<-f.service.gate
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter = %v", err)
	}
	if !f.enabled {
		t.Fatal("canceled waiter changed the system state")
	}
}

func TestAutostartUsesAppLifetimeAndStopsOnShutdown(t *testing.T) {
	f := newAutostartFixture(t)
	f.app.Run(func() {
		caller := f.app.Child()
		caller.Run(func() { f.service = newAutostart(f.app) })
		caller.Dispose()
	})
	if err := f.service.ctx.Err(); err != nil {
		t.Fatalf("service inherited its caller's temporary owner: %v", err)
	}
	queried := make(chan struct{})
	f.service.query = func(*core.Scope, func(bool)) { close(queried) }
	done := autostartWorker(func() error { return f.service.applySetting(true, nil) })
	select {
	case post := <-f.posts:
		post()
	case <-time.After(time.Second):
		t.Fatal("request did not reach the graph")
	}
	<-queried
	f.app.Dispose()
	if err := f.wait(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown wait = %v", err)
	}
}

func TestAutostartStartupDoesNotWaitOnGraph(t *testing.T) {
	f := newAutostartFixture(t)
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"general": map[string]any{"autoStart": true}}); err != nil {
		t.Fatal(err)
	}
	var requestOwner *core.Scope
	f.service.query = func(owner *core.Scope, done func(bool)) {
		requestOwner = owner
		done(f.enabled)
	}
	f.app.Run(func() { f.service.syncAsync(store) })
	if f.enabled {
		t.Fatal("startup ran the system command before returning to the graph")
	}
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	for requestOwner == nil || !requestOwner.Disposed() {
		select {
		case post := <-f.posts:
			post()
		case <-deadline.C:
			t.Fatal("startup synchronization could not finish its graph round trip")
		}
	}
	if !f.enabled {
		t.Fatal("startup did not apply the stored setting")
	}
}

func TestSettingsResetKeepsSettingsWhenAutostartFails(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"general": map[string]any{"autoStart": true}}); err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	model.setAutoStart = func(bool, func() error) error { return errors.New("not applied") }
	if err := model.Apply("settings.reset", nil); err == nil {
		t.Fatal("reset ignored the system failure")
	}
	if !store.Snapshot().General.AutoStart {
		t.Fatal("failed reset overwrote the previous setting")
	}
}
