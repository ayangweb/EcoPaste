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
		"history.retention":         "7d",
		"sensitive.handling":        "show",
		"window.position":           "remember",
		"window.defaultPinned":      true,
		"window.clearFiltersOnOpen": true,
		"window.middleClick":        true,
		"content.middleClickAction": "pastePlain",
		"content.confirmDelete":     false,
		"content.autoPaste":         "singleClickCopy",
		"content.updateOnReuse":     true,
		"content.noteDisplay":       "both",
		"capture.keepAllFormats":    true,
		"display.density":           "compact",
		"display.timeFormat":        "absolute",
		"history.maxCount":          "500",
		"history.maxStorageMb":      "2048",
		"content.sort":              "createdAtDesc",
	} {
		if err := model.Apply(path, value); err != nil {
			t.Fatalf("apply %s: %v", path, err)
		}
	}

	values := model.Load()
	if values.NoteDisplay != "both" {
		t.Error("note display did not persist")
	}
	if values.Retention != "7d" || values.SecretHandling != "show" ||
		values.WindowPosition != "remember" || !values.DefaultPinned || !values.ClearFiltersOnOpen || !values.MiddleClick || values.MiddleClickAction != "pastePlain" ||
		values.ConfirmDelete || values.AutoPaste != "singleClickCopy" ||
		!values.UpdateOnReuse || !values.KeepAllFormats || values.Density != "compact" || values.TimeFormat != "absolute" || values.MaxCount != 500 || values.MaxStorageMB != 2048 || values.Sort != "createdAtDesc" {
		t.Errorf("values = %+v", values)
	}
	cfg := store.Snapshot().Clipboard
	if cfg.History.Retention.Value != 7 || cfg.History.Retention.Unit != settings.RetentionDays {
		t.Errorf("retention = %+v", cfg.History.Retention)
	}
	if cfg.Window.Position != settings.PositionRemember || !cfg.Window.DefaultPinned || !cfg.Window.MiddleClick {
		t.Errorf("window = %+v", cfg.Window)
	}
	if !cfg.Capture.KeepAllFormats {
		t.Error("keepAllFormats was not stored")
	}
	if cfg.Display.TimeFormat != settings.TimeFormatAbsolute {
		t.Errorf("timeFormat was not stored: %q", cfg.Display.TimeFormat)
	}
}

func TestSettingsModelAppliesCaptureLimits(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	for path, value := range map[string]string{
		"capture.maxTextMb":  "32",
		"capture.maxImageMb": "200",
	} {
		if err := model.Apply(path, value); err != nil {
			t.Fatalf("apply %s: %v", path, err)
		}
	}
	capture := store.Snapshot().Clipboard.Capture
	if capture.MaxTextMB != 32 || capture.MaxImageMB != 200 {
		t.Fatalf("capture limits = %+v", capture)
	}
	for _, path := range []string{"capture.maxTextMb", "capture.maxImageMb"} {
		if err := model.Apply(path, "0"); err != nil {
			t.Fatalf("apply %s unlimited: %v", path, err)
		}
	}
	capture = store.Snapshot().Clipboard.Capture
	if capture.MaxTextMB != 0 || capture.MaxImageMB != 0 {
		t.Fatalf("unlimited capture limits = %+v", capture)
	}
	if err := model.Apply("capture.maxTextMb", "1025"); err == nil {
		t.Fatal("out-of-range capture limit was accepted")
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
	for index, change := range []struct {
		path  string
		value any
	}{
		{"content.sort", "useCountDesc"},
		{"sensitive.handling", "skip"},
		{"content.confirmDelete", false},
		{"content.autoFavorite", true},
		{"content.noteDisplay", string(settings.NoteDisplayOnly)},
		{"display.density", "comfortable"},
		{"display.timeFormat", "absolute"},
		{"window.clearFiltersOnOpen", true},
		{"window.defaultPinned", true},
		{"window.middleClick", true},
		{"content.middleClickAction", "pastePlain"},
	} {
		if err := model.Apply(change.path, change.value); err != nil {
			t.Fatal(err)
		}
		if want := index + 1; changed != want {
			t.Errorf("%s: refresh signals = %d, want %d", change.path, changed, want)
		}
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
	model.changeDataDir = func(parent string) error {
		changed = append(changed, parent)
		return nil
	}
	if err := model.Apply("general.dataDir", "/tmp/parent"); err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != "/tmp/parent" {
		t.Errorf("changed = %v", changed)
	}
}

func TestSettingsModelRestoresDefaultDataDir(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	restored := false
	model.restoreDataDir = func() error {
		restored = true
		return nil
	}
	if err := model.Apply("general.defaultDataDir", true); err != nil {
		t.Fatal(err)
	}
	if !restored {
		t.Error("restore callback was not called")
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
		{"content.copyThenHideWindow", true},
		{"content.updateOnReuse", true},
		{"capture.maxTextMb", "8"},
		{"capture.maxImageMb", "200"},
		{"capture.keepAllFormats", true},
		{"content.sort", "createdAtDesc"},
		{"window.position", "center"},
		{"window.defaultPinned", true},
		{"window.clearFiltersOnOpen", true},
		{"window.middleClick", true},
		{"content.middleClickAction", "pastePlain"},
		{"display.density", "comfortable"},
		{"content.autoPaste", "singleClickPaste"},
		{"content.confirmDelete", false},
		{"content.autoFavorite", true},
		{"content.noteDisplay", string(settings.NoteDisplayOnly)},
		{"history.retention", "3d"},
		{"history.maxCount", "10000"},
		{"history.maxStorageMb", "4096"},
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
		!snapshot.Clipboard.Capture.KeepAllFormats ||
		!snapshot.Clipboard.Content.AutoFavorite ||
		!snapshot.Clipboard.Content.UpdateOnReuse ||
		snapshot.Clipboard.Content.MiddleClickAction != settings.MiddleClickPastePlain ||
		snapshot.Clipboard.Content.NoteDisplay != settings.NoteDisplayOnly ||
		!snapshot.Clipboard.Window.DefaultPinned ||
		!snapshot.Clipboard.Window.ClearFiltersOnOpen ||
		snapshot.Clipboard.Display.Density != settings.DensityComfortable ||
		snapshot.Clipboard.History.Retention.Value != 3 ||
		snapshot.Clipboard.History.MaxCount != 10000 ||
		snapshot.Clipboard.History.MaxStorageMB != 4096 ||
		snapshot.Clipboard.Sensitive.Handling != settings.SecretHandlingSkip {
		t.Errorf("reopened settings = %+v", snapshot.Clipboard)
	}
}
