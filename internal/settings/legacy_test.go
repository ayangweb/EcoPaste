package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateLegacyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	legacy := `{
	  "appearance": {"theme": "light", "language": "en-US"},
	  "shortcuts": {"openClipboard": "Ctrl+Shift+C", "openPreference": "Ctrl+Shift+X"},
	  "clipboard": {
	    "capture": {"text": true, "html": false, "rtf": false, "image": false, "files": true,
	      "maxTextMb": 0, "maxImageMb": 512, "order": ["text", "files"]},
	    "content": {"autoPaste": "disabled", "copyPlain": true, "copyThenHideWindow": true,
	      "updateOnReuse": true, "showOriginalPreview": false, "autoFavorite": true,
	      "deleteConfirm": false, "sort": "useCountDesc"},
	    "display": {"textMaxLines": 5, "imageMaxHeight": 100, "fileMaxCount": 4},
	    "sensitive": {"collectSecrets": true, "redactSecrets": false},
	    "history": {"retention": {"value": 3, "unit": "months"}, "maxCount": 200},
	    "search": {"clearOnHide": false},
	    "window": {"position": "remember", "scrollToTopOnOpen": false,
	      "selectRangeOnOpen": "preserve"},
	    "filters": {"excludedAppIds": ["com.apple.keychainaccess"]}
	  }
	}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := MigrateLegacyFile(path)
	if err != nil {
		t.Fatalf("migrate legacy settings: %v", err)
	}
	if !result.Migrated || result.BackupPath == "" || len(result.ExcludedAppIDs) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if _, err := os.Stat(result.BackupPath); err != nil {
		t.Fatalf("backup missing: %v", err)
	}

	store, err := Open(path)
	if err != nil {
		t.Fatalf("open migrated settings: %v", err)
	}
	got := store.Snapshot()
	if got.Appearance.Theme != ThemeLight || got.Appearance.Language != LanguageEnUS {
		t.Fatalf("appearance = %+v", got.Appearance)
	}
	if got.Clipboard.Capture.MaxTextMB != 0 || got.Clipboard.Capture.MaxImageMB != 512 {
		t.Fatalf("capture sizes = %+v", got.Clipboard.Capture)
	}
	if !got.Clipboard.Content.UpdateOnReuse {
		t.Fatal("updateOnReuse was not imported")
	}
	if got.Clipboard.Display.Density != DensityComfortable {
		t.Fatalf("density = %q", got.Clipboard.Display.Density)
	}
	if got.Clipboard.Sensitive.Handling != SecretHandlingShow {
		t.Fatalf("sensitive = %q", got.Clipboard.Sensitive.Handling)
	}
	if got.Clipboard.History.Retention.Value != 3 || got.Clipboard.History.Retention.Unit != RetentionMonths ||
		got.Clipboard.History.MaxCount != 200 {
		t.Fatalf("history = %+v", got.Clipboard.History)
	}
	if got.Clipboard.Window.Position != PositionRemember || got.Clipboard.Window.ClearFiltersOnOpen {
		t.Fatalf("window = %+v", got.Clipboard.Window)
	}
}

func TestMigrateLegacyFileLeavesCurrentFormatUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	current, err := json.Marshal(Default())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, current, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := MigrateLegacyFile(path)
	if err != nil {
		t.Fatalf("migrate current settings: %v", err)
	}
	if result.Migrated || result.BackupPath != "" {
		t.Fatalf("current settings were treated as legacy: %+v", result)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(current) {
		t.Fatal("current settings file was modified")
	}
}

func TestMigrateLegacyFileWithoutFilters(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	legacy := `{"clipboard":{
	  "capture":{"text":true,"html":false,"rtf":false,"image":false,"files":true,"order":["text","files"]},
	  "content":{"deleteConfirm":false}
	}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := MigrateLegacyFile(path)
	if err != nil {
		t.Fatalf("migrate legacy settings without filters: %v", err)
	}
	if !result.Migrated || result.BackupPath == "" {
		t.Fatalf("result = %+v", result)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open migrated settings: %v", err)
	}
	if store.Snapshot().Clipboard.Content.ConfirmDelete {
		t.Fatal("deleteConfirm was not mapped")
	}
}

func TestLegacyExcludedAppsFindsBackupAfterMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	legacy := `{"clipboard":{"filters":{"excludedAppIds":["com.example.a","com.example.b"]}}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateLegacyFile(path); err != nil {
		t.Fatalf("migrate legacy settings: %v", err)
	}
	ids, err := LegacyExcludedApps(path)
	if err != nil {
		t.Fatalf("read exclusions from backup: %v", err)
	}
	if len(ids) != 2 || ids[0] != "com.example.a" || ids[1] != "com.example.b" {
		t.Fatalf("excluded apps = %v", ids)
	}
}

func TestMigrateLegacyFileWarnsWhenCaptureTypesWereDisabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	legacy := `{"clipboard":{"capture":{"text":false,"html":false,"rtf":false,"image":false,"files":false},
	  "filters":{"excludedAppIds":[]}}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := MigrateLegacyFile(path)
	if err != nil {
		t.Fatalf("migrate disabled capture: %v", err)
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("warnings = %v", result.Warnings)
	}
	if _, err := Open(path); err != nil {
		t.Fatalf("open migrated settings: %v", err)
	}
}

func TestMigrateLegacyFileWarnsWhenCopyPlainWasEnabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	legacy := `{"clipboard":{"content":{"copyPlain":true},"filters":{"excludedAppIds":[]}}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := MigrateLegacyFile(path)
	if err != nil {
		t.Fatalf("migrate copyPlain: %v", err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "copy-as-plain-text") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
	if _, err := Open(path); err != nil {
		t.Fatalf("open migrated settings: %v", err)
	}
}
