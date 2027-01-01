package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestDesktopMiddleClickSettingsStayIndependent(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	var notified []bool
	changes := 0
	config.onChanged = func() { changes++ }
	config.onMiddleClick = func(enabled bool) { notified = append(notified, enabled) }
	for _, change := range []struct {
		path   string
		value  any
		wake   bool
		action settings.MiddleClickAction
		hooks  int
	}{
		{"content.middleClickAction", string(settings.MiddleClickPastePlain), false, settings.MiddleClickPastePlain, 0},
		{"window.middleClick", true, true, settings.MiddleClickPastePlain, 1},
		{"content.middleClickAction", string(settings.MiddleClickDisabled), true, settings.MiddleClickDisabled, 1},
		{"window.middleClick", false, false, settings.MiddleClickDisabled, 2},
	} {
		if err := config.Apply(change.path, change.value); err != nil {
			t.Fatal(err)
		}
		if values := config.Load(); values.MiddleClick != change.wake || values.MiddleClickAction != string(change.action) {
			t.Fatalf("after %s=%v: loaded wake=%v, action=%s; want %v, %s",
				change.path, change.value, values.MiddleClick, values.MiddleClickAction, change.wake, change.action)
		}
		if len(notified) != change.hooks {
			t.Fatalf("after %s=%v: global hook updates=%d, want %d", change.path, change.value, len(notified), change.hooks)
		}
		reopened, err := settings.Open(store.Path())
		if err != nil {
			t.Fatal(err)
		}
		if cfg := reopened.Snapshot().Clipboard; cfg.Window.MiddleClick != change.wake || cfg.Content.MiddleClickAction != change.action {
			t.Fatalf("after %s=%v: persisted wake=%v, action=%s; want %v, %s",
				change.path, change.value, cfg.Window.MiddleClick, cfg.Content.MiddleClickAction, change.wake, change.action)
		}
	}
	if changes != 4 || len(notified) != 2 || !notified[0] || notified[1] {
		t.Fatalf("settings notifications=%d, global hook states=%v; want 4, [true false]", changes, notified)
	}
}
