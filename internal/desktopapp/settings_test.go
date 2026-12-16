package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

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

func TestDesktopSettingsWithoutStoreIsReadOnly(t *testing.T) {
	config := &desktopSettings{}
	if err := config.Apply("content.autoFavorite", true); err != nil {
		t.Fatalf("read-only apply returned error: %v", err)
	}
	if config.Load().Sort == "" {
		t.Fatal("default values were not loaded")
	}
}
