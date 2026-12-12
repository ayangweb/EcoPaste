package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestSettingsModelAppliesPaths(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	for path, value := range map[string]any{
		"copyPlain":               true,
		"history.retention":       "7d",
		"sensitive.handling":      "show",
		"window.position":         "remember",
		"window.restoreSelection": false,
		"content.confirmDelete":   false,
		"content.autoPaste":       "singleClickCopy",
		"display.density":         "compact",
		"history.maxCount":        "500",
		"sort":                    "createdAtDesc",
	} {
		if err := model.Apply(path, value); err != nil {
			t.Fatalf("apply %s: %v", path, err)
		}
	}

	values := model.Load()
	if !values.CopyPlain || values.Retention != "7d" || values.SecretHandling != "show" ||
		values.WindowPosition != "remember" || values.RestoreSelection ||
		values.ConfirmDelete || values.AutoPaste != "singleClickCopy" ||
		values.Density != "compact" || values.MaxCount != 500 || values.Sort != "createdAtDesc" {
		t.Errorf("values = %+v", values)
	}
	cfg := store.Snapshot().Clipboard
	if cfg.History.Retention.Value != 7 || cfg.History.Retention.Unit != settings.RetentionDays {
		t.Errorf("retention = %+v", cfg.History.Retention)
	}
	if cfg.Window.Position != settings.PositionRemember {
		t.Errorf("window position = %q", cfg.Window.Position)
	}
}

func TestSettingsModelOpensLogs(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	opened := false
	model.openLogs = func() error {
		opened = true
		return nil
	}
	if err := model.Apply("logs.open", true); err != nil {
		t.Fatal(err)
	}
	if !opened {
		t.Fatal("open log directory action was not invoked")
	}
}

func TestSettingsModelSignalsListRefresh(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	changed := 0
	model.onChanged = func() { changed++ }
	for _, change := range []struct {
		path  string
		value any
	}{
		{"sort", "useCountDesc"},
		{"sensitive.handling", "skip"},
		{"content.confirmDelete", false},
		{"content.autoFavorite", true},
		{"content.showOriginalPreview", false},
		{"display.density", "comfortable"},
		{"window.restoreSelection", false},
	} {
		if err := model.Apply(change.path, change.value); err != nil {
			t.Fatal(err)
		}
	}
	if changed != 7 {
		t.Errorf("refresh signals = %d, want 7", changed)
	}
}

func TestRetentionEncoding(t *testing.T) {
	cases := map[settings.Retention]string{
		{Unit: settings.RetentionForever}:          "forever",
		{Value: 2, Unit: settings.RetentionHours}:  "2h",
		{Value: 3, Unit: settings.RetentionDays}:   "3d",
		{Value: 2, Unit: settings.RetentionWeeks}:  "2w",
		{Value: 1, Unit: settings.RetentionMonths}: "1mo",
	}
	for retention, want := range cases {
		if got := encodeRetention(retention); got != want {
			t.Errorf("encodeRetention(%+v) = %q, want %q", retention, got, want)
		}
		decoded, err := decodeRetention(want)
		if err != nil {
			t.Fatal(err)
		}
		if decoded != retention {
			t.Errorf("decodeRetention(%q) = %+v, want %+v", want, decoded, retention)
		}
	}
}

func TestSettingsModelRejectsUnknownPath(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := newSettingsModel(store).Apply("missing", true); err == nil {
		t.Error("unknown path was accepted")
	}
}

func TestSettingsModelAppliesTheme(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	var applied []string
	model.setAppearance = func(theme string) error {
		applied = append(applied, theme)
		return nil
	}
	if err := model.Apply("appearance.theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().Appearance.Theme != settings.ThemeDark {
		t.Errorf("theme = %q", store.Snapshot().Appearance.Theme)
	}
	if model.Load().Theme != "dark" {
		t.Errorf("loaded theme = %q", model.Load().Theme)
	}
	if len(applied) != 1 || applied[0] != "dark" {
		t.Errorf("appearance applications = %v", applied)
	}
}

func TestSettingsModelAppliesLanguage(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	var applied []string
	model.setLanguage = func(language string) error {
		applied = append(applied, language)
		return nil
	}
	if err := model.Apply("appearance.language", "en-US"); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().Appearance.Language != settings.LanguageEnUS {
		t.Errorf("language = %q", store.Snapshot().Appearance.Language)
	}
	if model.Load().Language != "en-US" {
		t.Errorf("loaded language = %q", model.Load().Language)
	}
	if len(applied) != 1 || applied[0] != "en-US" {
		t.Errorf("language applications = %v", applied)
	}
}

func TestSettingsModelRunsBackupActions(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	var actions []string
	model.exportBackup = func() { actions = append(actions, "export") }
	model.importBackup = func() { actions = append(actions, "import") }
	if err := model.Apply("backup.export", true); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("backup.import", true); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0] != "export" || actions[1] != "import" {
		t.Errorf("backup actions = %v", actions)
	}

	missing := newSettingsModel(store)
	if err := missing.Apply("backup.export", true); err == nil {
		t.Error("missing export callback did not fail")
	}
}

func TestSettingsModelChecksUpdates(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	checked := 0
	model.checkUpdates = func() { checked++ }
	if err := model.Apply("update.check", true); err != nil {
		t.Fatal(err)
	}
	if checked != 1 {
		t.Errorf("update checked %d times", checked)
	}

	if err := newSettingsModel(store).Apply("update.check", true); err == nil {
		t.Error("missing update callback did not fail")
	}
}

func TestSettingsModelChangesDataDir(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	var changed []string
	restarted := false
	model.changeDataDir = func(parent string) error {
		changed = append(changed, parent)
		return nil
	}
	model.restart = func() { restarted = true }
	if err := model.Apply("general.dataDir", "/tmp/parent"); err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != "/tmp/parent" || !restarted {
		t.Errorf("changed = %v, restarted = %t", changed, restarted)
	}
}

func TestSettingsModelRestoresDefaultDataDir(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	restored := false
	restarted := false
	model.restoreDataDir = func() error {
		restored = true
		return nil
	}
	model.restart = func() { restarted = true }
	if err := model.Apply("general.defaultDataDir", true); err != nil {
		t.Fatal(err)
	}
	if !restored || !restarted {
		t.Errorf("restored = %t, restarted = %t", restored, restarted)
	}
}

func TestSettingsModelAppliesAutostart(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	var applied []bool
	model.setAutoStart = func(enabled bool, persist func() error) error {
		applied = append(applied, enabled)
		return persist()
	}
	if err := model.Apply("general.autoStart", true); err != nil {
		t.Fatal(err)
	}
	if !store.Snapshot().General.AutoStart {
		t.Error("autostart setting was not persisted")
	}
	if len(applied) != 1 || !applied[0] {
		t.Errorf("autostart applications = %v", applied)
	}
	if !model.Load().AutoStart {
		t.Error("autostart setting was not loaded")
	}
}

func TestSettingsModelKeepsAutostartWhenNativeApplyFails(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	model.setAutoStart = func(bool, func() error) error { return errors.New("not permitted") }
	if err := model.Apply("general.autoStart", true); err == nil {
		t.Fatal("native failure was ignored")
	}
	if store.Snapshot().General.AutoStart {
		t.Error("autostart setting was persisted after native failure")
	}
}

func TestResetSettingsRestoresDefaultsAndSideEffects(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"general": map[string]any{"autoStart": true},
		"appearance": map[string]any{
			"theme":    "dark",
			"language": "en-US",
		},
		"clipboard": map[string]any{
			"content": map[string]any{"copyPlain": true},
			"history": map[string]any{"maxCount": 20},
			"display": map[string]any{"density": "compact"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	var autoStart bool
	var theme, language string
	rebound, redisplayed := false, false
	model.setAutoStart = func(on bool, persist func() error) error { autoStart = on; return persist() }
	model.setAppearance = func(name string) error { theme = name; return nil }
	model.setLanguage = func(name string) error { language = name; return nil }
	model.onShortcutsChanged = func(string) error { rebound = true; return nil }
	model.onChanged = func() { redisplayed = true }

	if err := model.Apply("settings.reset", true); err != nil {
		t.Fatal(err)
	}
	defaults := settings.Default()
	if store.Snapshot().Clipboard.Content.CopyPlain {
		t.Error("copyPlain was not reset")
	}
	if store.Snapshot().Clipboard.Display.Density != settings.DensityStandard {
		t.Error("density was not reset")
	}
	if autoStart != defaults.General.AutoStart {
		t.Errorf("autostart = %v", autoStart)
	}
	if theme != string(defaults.Appearance.Theme) {
		t.Errorf("theme = %q", theme)
	}
	if language != string(defaults.Appearance.Language) {
		t.Errorf("language = %q", language)
	}
	if !rebound || !redisplayed {
		t.Errorf("rebound = %v, redisplayed = %v", rebound, redisplayed)
	}
}

func TestSettingsModelAcceptsEveryVisiblePath(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	// The native login item and appearance calls need AppKit's main queue;
	// their own tests use fakes, so leave them out here.
	model.setAutoStart = nil
	model.setAppearance = nil
	cases := []struct {
		path  string
		value any
	}{
		{"general.autoStart", true},
		{"general.trayIcon", false},
		{"shortcuts.openClipboard", "Command+Shift+K"},
		{"shortcuts.openPreference", "Command+Shift+J"},
		{"appearance.theme", "dark"},
		{"appearance.language", "en-US"},
		{"copyThenHideWindow", true},
		{"capture.maxTextMb", "8"},
		{"capture.maxImageMb", "200"},
		{"sort", "createdAtDesc"},
		{"window.position", "center"},
		{"window.restoreSelection", false},
		{"display.density", "comfortable"},
		{"content.autoPaste", "singleClickPaste"},
		{"content.confirmDelete", false},
		{"content.autoFavorite", true},
		{"content.showOriginalPreview", false},
		{"copyPlain", true},
		{"history.retention", "3d"},
		{"history.maxCount", "10000"},
		{"sensitive.handling", "skip"},
	}
	for _, tc := range cases {
		if err := model.Apply(tc.path, tc.value); err != nil {
			t.Errorf("apply %s: %v", tc.path, err)
		}
	}
	reopened, err := settings.Open(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	snapshot := reopened.Snapshot()
	if snapshot.General.TrayIcon ||
		snapshot.Clipboard.Capture.MaxTextMB != 8 ||
		snapshot.Clipboard.Capture.MaxImageMB != 200 ||
		!snapshot.Clipboard.Content.AutoFavorite ||
		snapshot.Clipboard.Content.ShowOriginalPreview ||
		snapshot.Clipboard.Window.RestoreSelection ||
		snapshot.Clipboard.Display.Density != settings.DensityComfortable ||
		snapshot.Clipboard.History.Retention.Value != 3 ||
		snapshot.Clipboard.History.MaxCount != 10000 ||
		snapshot.Clipboard.Sensitive.Handling != settings.SecretHandlingSkip {
		t.Errorf("reopened settings = %+v", snapshot.Clipboard)
	}
}
