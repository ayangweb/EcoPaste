package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestDesktopSettingsDefaultPinnedPersistsAndNotifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), settings.FileName)
	store, err := settings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	changes := 0
	config := &desktopSettings{store: store, onChanged: func() { changes++ }}
	if config.Load().DefaultPinned {
		t.Fatal("window should not be pinned by default")
	}
	for _, enabled := range []bool{true, false} {
		if err := config.Apply("window.defaultPinned", enabled); err != nil {
			t.Fatal(err)
		}
		reopened, err := settings.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := reopened.Snapshot().Clipboard.Window.DefaultPinned; got != enabled {
			t.Fatalf("saved defaultPinned=%v, want %v", got, enabled)
		}
		if got := config.Load().DefaultPinned; got != enabled {
			t.Fatalf("loaded defaultPinned=%v, want %v", got, enabled)
		}
	}
	if err := config.Apply("window.defaultPinned", "true"); err == nil {
		t.Fatal("invalid defaultPinned type was accepted")
	}
	if changes != 2 || config.Load().DefaultPinned {
		t.Fatalf("failed apply changed persisted setting or notification count: changes=%d", changes)
	}
}
