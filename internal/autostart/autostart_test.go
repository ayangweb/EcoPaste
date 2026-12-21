package autostart

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestApplySettingVerifiesSystemStateBeforePersisting(t *testing.T) {
	posts := make(chan func(), 16)
	app := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(app.Dispose)
	service := New(app)
	var calls []string
	enabled := false
	service.Query = func(_ *core.Scope, done func(bool)) {
		calls = append(calls, "query")
		done(enabled)
	}
	service.Set = func(_ *core.Scope, on bool) {
		if on {
			calls = append(calls, "enable")
		} else {
			calls = append(calls, "disable")
		}
		enabled = on
	}
	result := make(chan error, 1)
	go func() {
		result <- service.ApplySetting(true, func() error {
			calls = append(calls, "save")
			return nil
		})
	}()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case err := <-result:
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{"query", "enable", "query", "save"}; !slices.Equal(calls, want) {
				t.Fatalf("calls = %v, want %v", calls, want)
			}
			if !enabled {
				t.Fatal("system login item was not enabled")
			}
			return
		case post := <-posts:
			post()
		case <-timer.C:
			t.Fatal("autostart worker did not finish")
		}
	}
}
