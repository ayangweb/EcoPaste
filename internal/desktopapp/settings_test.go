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

func TestDesktopSettingsAppliesShortcutsAndNotifies(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	var notified []settings.Shortcuts
	config.onShortcuts = func(bindings settings.Shortcuts) {
		notified = append(notified, bindings)
	}
	var suspended []bool
	config.onShortcutRecording = func(recording bool) {
		suspended = append(suspended, recording)
	}
	config.SetShortcutsSuspended(true)
	config.SetShortcutsSuspended(false)
	if len(suspended) != 2 || !suspended[0] || suspended[1] {
		t.Fatalf("suspension callbacks = %v, want [true false]", suspended)
	}
	if err := config.Apply("shortcuts.openClipboard", "Control+Shift+K"); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Control+Shift+K" {
		t.Fatalf("stored openClipboard = %q, want Control+Shift+K", got)
	}
	if got := config.Load().OpenClipboardShortcut; got != "Control+Shift+K" {
		t.Fatalf("Load openClipboard = %q", got)
	}
	if len(notified) != 1 || notified[0].OpenClipboard != "Control+Shift+K" {
		t.Fatalf("shortcut notifications = %+v", notified)
	}
	if err := config.Apply("shortcuts.openPreference", ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenPreference; got != "" {
		t.Fatalf("stored openPreference = %q, want empty", got)
	}
	if len(notified) != 2 || notified[1].OpenPreference != "" {
		t.Fatalf("shortcut notifications after clear = %+v", notified)
	}
	if err := config.Apply("shortcuts.openPreference", "Control+Shift+K"); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	if len(notified) != 2 {
		t.Fatalf("failed shortcut update notified listeners: %+v", notified)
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
