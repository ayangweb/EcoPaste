package desktopapp

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

var errAutostartUnavailable = errors.New("autostart unavailable")

func TestDesktopSettingsApplyPersistsAndNotifies(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store, dataDir: "data-root"}
	var theme, language string
	config.onAppearance = func(nextTheme, nextLanguage string) {
		theme, language = nextTheme, nextLanguage
	}
	if err := config.Apply("content.autoFavorite", true); err != nil {
		t.Fatal(err)
	}
	if !store.Snapshot().Clipboard.Content.AutoFavorite {
		t.Fatal("autoFavorite was not written")
	}
	if !config.Load().AutoFavorite {
		t.Fatal("Load did not reflect autoFavorite")
	}
	if err := config.Apply("appearance.theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().Appearance.Theme != settings.ThemeDark {
		t.Fatalf("stored theme = %q, want dark", store.Snapshot().Appearance.Theme)
	}
	if theme != "dark" {
		t.Fatalf("appearance callback theme = %q, want dark", theme)
	}
	if language != string(store.Snapshot().Appearance.Language) {
		t.Fatalf("appearance callback language = %q", language)
	}
	if err := config.Apply("unknown.path", true); err == nil {
		t.Fatal("unknown path was accepted")
	}
}

func TestDesktopSettingsAutostartGoesThroughNativeServiceBeforePersisting(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	var applied []bool
	config.onAutoStart = func(enabled bool, persist func() error) error {
		applied = append(applied, enabled)
		if !enabled {
			return errAutostartUnavailable
		}
		return persist()
	}
	if err := config.Apply("general.autoStart", true); err != nil {
		t.Fatal(err)
	}
	if !store.Snapshot().General.AutoStart || !config.Load().AutoStart {
		t.Fatal("autoStart was not persisted through the native service")
	}
	if err := config.Apply("general.autoStart", false); err == nil {
		t.Fatal("native autostart failure was ignored")
	}
	if !store.Snapshot().General.AutoStart {
		t.Fatal("autoStart was persisted after the native service failed")
	}
	if len(applied) != 2 || applied[0] != true || applied[1] != false {
		t.Fatalf("autostart requests = %v, want [true false]", applied)
	}
}

func TestDesktopSettingsWithoutStoreIsReadOnly(t *testing.T) {
	config := &desktopSettings{}
	if err := config.Apply("content.autoFavorite", true); err != nil {
		t.Fatalf("read-only apply returned error: %v", err)
	}
	if config.Load().Sort == "" {
		t.Fatal("default values were not loaded")
	}
}
