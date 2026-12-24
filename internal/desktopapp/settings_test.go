package desktopapp

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

var errAutostartUnavailable = errors.New("autostart unavailable")

func TestDesktopSettingsApplyPersistsAndNotifies(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store, dataDir: func() string { return "data-root" }}
	var theme, language string
	changes := 0
	config.onChanged = func() { changes++ }
	config.onAppearance = func(nextTheme, nextLanguage string) {
		theme, language = nextTheme, nextLanguage
	}
	if err := config.Apply("content.autoFavorite", true); err != nil {
		t.Fatal(err)
	}
	if changes != 1 {
		t.Fatalf("change notifications = %d, want 1", changes)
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
	if changes != 2 {
		t.Fatalf("change notifications after failed apply = %d, want 2", changes)
	}
}

func TestDesktopSettingsAppliesShortcutsAndNotifies(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	changes := 0
	config.onChanged = func() { changes++ }
	var notified []settings.Shortcuts
	config.onShortcuts = func(bindings settings.Shortcuts, changed string) error {
		if changed == "" {
			t.Fatal("shortcut update did not report the changed binding")
		}
		notified = append(notified, bindings)
		return nil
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
	if got := config.Load().Shortcuts[shortcut.GlobalOpenClipboard]; got.Binding != "Control+Shift+K" || !got.Enabled || !got.Custom {
		t.Fatalf("Load openClipboard = %+v", got)
	}
	if len(notified) != 1 || notified[0].OpenClipboard != "Control+Shift+K" {
		t.Fatalf("shortcut notifications = %+v", notified)
	}
	if err := config.Apply("shortcuts.openPreference.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenPreference; got != "Alt+X" {
		t.Fatalf("disabling discarded openPreference = %q", got)
	}
	if got := config.Load().Shortcuts[shortcut.GlobalOpenPreference]; got.Binding != "Alt+X" || got.Enabled || got.Custom {
		t.Fatalf("Load disabled openPreference = %+v", got)
	}
	if len(notified) != 2 || notified[1].EffectiveGlobal("openPreference") != "" {
		t.Fatalf("shortcut notifications after disable = %+v", notified)
	}
	if err := config.Apply("shortcuts.openPreference.enabled", true); err != nil {
		t.Fatal(err)
	}
	if err := config.Apply("shortcuts.openPreference", "Control+Shift+K"); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	if len(notified) != 3 {
		t.Fatalf("failed shortcut update notified listeners: %+v", notified)
	}
	if changes != 3 {
		t.Fatalf("change notifications = %d, want 3", changes)
	}
}

func TestDesktopSettingsAppliesInAppShortcutOperations(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	changes := 0
	config.onChanged = func() { changes++ }
	if err := config.Apply("shortcuts.app.copy", "Control+Shift+Y"); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["copy"]; got.Binding != "Control+Shift+Y" || got.Disabled {
		t.Fatalf("stored copy override = %+v", got)
	}
	if got := config.Load().Shortcuts["copy"]; got.Binding != "Control+Shift+Y" || !got.Enabled || !got.Custom {
		t.Fatalf("Load copy = %+v", got)
	}
	if err := config.Apply("shortcuts.app.copy.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["copy"]; got.Binding != "Control+Shift+Y" || !got.Disabled {
		t.Fatalf("disabled copy override = %+v", got)
	}
	if got := config.Load().Shortcuts["copy"]; got.Binding != "Control+Shift+Y" || got.Enabled || !got.Custom {
		t.Fatalf("Load disabled copy = %+v", got)
	}
	if err := config.Apply("shortcuts.app.copy.reset", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Snapshot().Shortcuts.App["copy"]; ok {
		t.Fatal("copy reset left an override")
	}
	if got := config.Load().Shortcuts["copy"]; got.Binding != "Control+C" || !got.Enabled || got.Custom {
		t.Fatalf("Load reset copy = %+v", got)
	}
	if err := config.Apply("shortcuts.app.copy", "Alt+C"); err == nil {
		t.Fatal("in-app shortcut shadowing a global one was accepted")
	}
	if err := config.Apply("shortcuts.app.activate", "Control+E"); err == nil {
		t.Fatal("binding edit on a fixed action was accepted")
	}
	if err := config.Apply("shortcuts.app.activate.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["activate"]; !got.Disabled || got.Binding != "" {
		t.Fatalf("disabled activate override = %+v", got)
	}
	if err := config.Apply("shortcuts.app.activate.reset", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Snapshot().Shortcuts.App["activate"]; ok {
		t.Fatal("activate reset left an override")
	}
	if changes != 5 {
		t.Fatalf("change notifications = %d, want 5", changes)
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

func TestDesktopSettingsAppliesCaptureAndHistoryLimits(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	for path, value := range map[string]string{
		"capture.maxTextMb":    "32",
		"capture.maxImageMb":   "200",
		"history.retention":    "3mo",
		"history.maxCount":     "5000",
		"history.maxStorageMb": "8192",
	} {
		if err := config.Apply(path, value); err != nil {
			t.Fatalf("Apply(%q, %q): %v", path, value, err)
		}
	}
	snapshot := store.Snapshot()
	if snapshot.Clipboard.Capture.MaxTextMB != 32 || snapshot.Clipboard.Capture.MaxImageMB != 200 {
		t.Fatalf("stored capture limits = %+v", snapshot.Clipboard.Capture)
	}
	if snapshot.Clipboard.History.Retention != (settings.Retention{Value: 3, Unit: settings.RetentionMonths}) ||
		snapshot.Clipboard.History.MaxCount != 5000 || snapshot.Clipboard.History.MaxStorageMB != 8192 {
		t.Fatalf("stored history limits = %+v", snapshot.Clipboard.History)
	}
	values := config.Load()
	if values.MaxTextMB != 32 || values.MaxImageMB != 200 || values.Retention != "3mo" ||
		values.MaxCount != 5000 || values.MaxStorageMB != 8192 {
		t.Fatalf("loaded values = %+v", values)
	}
	for path, value := range map[string]string{
		"capture.maxTextMb":    "2048",
		"capture.maxImageMb":   "bad",
		"history.retention":    "2y",
		"history.maxCount":     "many",
		"history.maxStorageMb": "NaN",
	} {
		if err := config.Apply(path, value); err == nil {
			t.Errorf("Apply(%q, %q) was accepted", path, value)
		}
	}
	if after := store.Snapshot(); after.Clipboard != snapshot.Clipboard {
		t.Fatalf("invalid values changed settings: %+v", after.Clipboard)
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

func TestDesktopSettingsLoadsAndAppliesSourceApps(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	var applied []presentation.SettingsAppSelection
	config := &desktopSettings{
		store: store,
		listApps: func() []presentation.SettingsApp {
			return []presentation.SettingsApp{{ID: `C:\Apps\Notepad.exe`, Name: "Notepad", Mode: sourceapp.ModeAllowed}}
		},
		setAppMode: func(_ context.Context, id, name string, mode sourceapp.Mode) error {
			applied = append(applied, presentation.SettingsAppSelection{ID: id, Name: name, Mode: mode})
			return nil
		},
	}
	values := config.Load()
	if len(values.Apps) != 1 || values.Apps[0].Name != "Notepad" {
		t.Fatalf("loaded apps = %+v", values.Apps)
	}
	selection := presentation.SettingsAppSelection{ID: `C:\Apps\Notepad.exe`, Name: "Notepad", Mode: sourceapp.ModeBlockCapture | sourceapp.ModePastePlain}
	if err := config.Apply(presentation.SourceAppModePath, selection); err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || applied[0] != selection {
		t.Fatalf("applied selections = %+v, want %+v", applied, selection)
	}
	for _, invalid := range []presentation.SettingsAppSelection{
		{ID: "", Mode: sourceapp.ModeBlockCapture},
		{ID: `C:\Apps\Notepad.exe`, Mode: sourceapp.ModeBlockCapture | sourceapp.ModeCopyPlain},
	} {
		if err := config.Apply(presentation.SourceAppModePath, invalid); err == nil {
			t.Fatalf("invalid source app selection %+v was accepted", invalid)
		}
	}
	if len(applied) != 1 {
		t.Fatalf("invalid selections reached callback: %+v", applied)
	}
}

func TestDesktopSettingsAboutActions(t *testing.T) {
	config := &desktopSettings{}
	if err := config.CheckForUpdates(); err == nil || err.Error() != i18n.T(i18n.UpdateCheckFailedTitle) {
		t.Fatalf("unset update callback error = %v, want %s", err, i18n.T(i18n.UpdateCheckFailedTitle))
	}
	actions := []struct {
		key  i18n.Key
		call func() error
	}{
		{i18n.SettingsCopyFailed, config.CopyDiagnostics},
		{i18n.OpenLogsFailed, config.OpenLogs},
		{i18n.ErrorOpenLink, config.OpenSource},
		{i18n.ErrorOpenLink, config.OpenIssues},
	}
	for _, action := range actions {
		if err := action.call(); err == nil || err.Error() != i18n.T(action.key) {
			t.Fatalf("unset about callback error = %v, want %s", err, i18n.T(action.key))
		}
	}

	var updates, diagnostics, logs int
	var links []string
	config.checkUpdates = func() { updates++ }
	config.copyDiagnostics = func() error { diagnostics++; return nil }
	config.openLogs = func() error { logs++; return nil }
	config.openLink = func(target string) error {
		links = append(links, target)
		return nil
	}
	for _, call := range []func() error{
		config.CheckForUpdates,
		config.CopyDiagnostics, config.OpenLogs, config.OpenSource, config.OpenIssues,
	} {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	if updates != 1 || diagnostics != 1 || logs != 1 {
		t.Fatalf("about callbacks = update %d, diagnostics %d, logs %d", updates, diagnostics, logs)
	}
	if len(links) != 2 || links[0] != sourceURL || links[1] != issuesURL {
		t.Fatalf("opened links = %v, want %q and %q", links, sourceURL, issuesURL)
	}
}
