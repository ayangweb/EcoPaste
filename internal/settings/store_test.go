package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOpenCreatesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot()
	if got := got.Shortcuts.OpenClipboard; !got.Enabled || got.Keys != "Alt+C" {
		t.Errorf("open clipboard = %+v", got)
	}
	if !got.Shortcuts.WinV {
		t.Error("Win+V override default is off")
	}
	if got.Clipboard.Display.Density != DensityStandard {
		t.Errorf("density = %q", got.Clipboard.Display.Density)
	}
	if got.Clipboard.Display.TimeFormat != TimeFormatRelative {
		t.Errorf("time format = %q", got.Clipboard.Display.TimeFormat)
	}
	if !got.Clipboard.Content.ConfirmDelete {
		t.Error("delete confirmation default is off")
	}
	if got.General.RunAsAdmin {
		t.Error("run as administrator default is off")
	}
	if got.Clipboard.Content.UpdateOnReuse {
		t.Error("update on reuse default is on")
	}
	if got.Clipboard.Sensitive.Handling != SecretHandlingMask {
		t.Errorf("sensitive handling = %q", got.Clipboard.Sensitive.Handling)
	}
	if got.Appearance.Language != LanguageAuto {
		t.Errorf("default language = %q", got.Appearance.Language)
	}
	if got.Clipboard.Capture.MaxTextMB != 0 || got.Clipboard.Capture.MaxImageMB != 0 {
		t.Errorf("capture limits default = %+v, want unlimited", got.Clipboard.Capture)
	}
	if got.Clipboard.Capture.KeepAllFormats {
		t.Error("keep all formats default is on")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("settings file missing: %v", err)
	}
}

func TestUpdateAcceptsAutoLanguage(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"appearance": map[string]any{"language": "auto"},
	}); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Appearance.Language; got != LanguageAuto {
		t.Fatalf("language = %q", got)
	}
}

func TestUpdateUnchangedSkipsNotification(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	changes, stop := store.Changes()
	defer stop()
	previous := store.Snapshot()
	next, err := store.Update(map[string]any{"appearance": map[string]any{"language": "auto"}})
	if err != nil {
		t.Fatal(err)
	}
	if next != previous || store.Snapshot() != previous {
		t.Fatalf("settings changed on a no-op patch: %+v", next)
	}
	select {
	case <-changes:
		t.Fatal("no-op update notified subscribers")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestLoadKeepsDefaultsForMissingFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"general":{"autoStart":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot()
	if !got.General.AutoStart {
		t.Error("autoStart not loaded")
	}
	if !got.Shortcuts.WinV {
		t.Error("Win+V override default lost for missing field")
	}
	if got.Clipboard.Display.Density != DensityStandard {
		t.Errorf("density default lost: %q", got.Clipboard.Display.Density)
	}
	if got.Clipboard.Display.TimeFormat != TimeFormatRelative {
		t.Errorf("time format default lost: %q", got.Clipboard.Display.TimeFormat)
	}
	if got.Clipboard.Window.Position != PositionFollowCursor ||
		got.Clipboard.Window.DefaultPinned ||
		got.Clipboard.Window.ClearFiltersOnOpen || got.Clipboard.Window.ScrollToTopOnOpen ||
		got.Clipboard.Window.MiddleClick || got.Clipboard.Content.MiddleClickAction != MiddleClickDisabled {
		t.Errorf("window defaults lost: %+v", got.Clipboard.Window)
	}
}

func TestOpenFallsBackToDefaultsForUnreadableSettings(t *testing.T) {
	cases := map[string]string{
		"empty":        "",
		"truncated":    `{"general":`,
		"wrong type":   `{"general":{"autoStart":"yes"}}`,
		"unknown enum": `{"appearance":{"theme":"sepia"}}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			store, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := store.Snapshot(), Default(); !reflect.DeepEqual(got, want) {
				t.Errorf("settings = %+v, want defaults", got)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != content {
				t.Error("unreadable settings file was overwritten during startup")
			}
		})
	}
}

func TestSettingsJSONRoundTripsPublishedCamelCase(t *testing.T) {
	want := Default()
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		`"autoStart"`,
		`"runAsAdmin"`,
		`"confirmDelete"`,
		`"density"`,
		`"timeFormat"`,
		`"clearFiltersOnOpen"`,
		`"handling"`,
		`"maxStorageMb"`,
		`"winV"`,
	} {
		if !strings.Contains(string(data), key) {
			t.Errorf("encoded settings missing %s", key)
		}
	}
	var got Settings
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
}

func TestUpdateDeepMergesObjects(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.Update(map[string]any{
		"general": map[string]any{"autoStart": true, "runAsAdmin": true},
		"clipboard": map[string]any{
			"display": map[string]any{"density": "compact", "timeFormat": "absolute"},
			"sensitive": map[string]any{
				"handling": "show",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !next.General.AutoStart || !next.General.RunAsAdmin || next.Clipboard.Display.Density != DensityCompact ||
		next.Clipboard.Display.TimeFormat != TimeFormatAbsolute ||
		next.Clipboard.Sensitive.Handling != SecretHandlingShow {
		t.Errorf("updated settings = %+v", next)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"display": map[string]any{"density": "comfortable"}},
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := reopened.Snapshot().Clipboard.Display, (Display{Density: DensityComfortable, TimeFormat: TimeFormatAbsolute}); got != want {
		t.Errorf("reopened display after density patch = %+v, want %+v", got, want)
	}
}

func TestUpdateRejectsInvalidValuesWithoutChangingSettings(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	before := store.Snapshot()
	path := store.Path()
	beforeData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	patches := []map[string]any{
		{"appearance": map[string]any{"theme": "sepia"}},
		{"clipboard": map[string]any{"display": map[string]any{"density": "wide"}}},
		{"clipboard": map[string]any{"display": map[string]any{"timeFormat": "clock"}}},
		{"clipboard": map[string]any{"sensitive": map[string]any{"handling": "hide"}}},
		{"clipboard": map[string]any{"window": map[string]any{"position": "locked"}}},
		{"clipboard": map[string]any{"content": map[string]any{"autoPaste": "tripleClick"}}},
		{"clipboard": map[string]any{"capture": map[string]any{"maxTextMb": 1025}}},
		{"clipboard": map[string]any{"capture": map[string]any{"maxImageMb": 1025}}},
		{"clipboard": map[string]any{"history": map[string]any{"maxStorageMb": 1024*1024 + 1}}},
	}
	for _, patch := range patches {
		if _, err := store.Update(patch); err == nil {
			t.Errorf("invalid patch accepted: %v", patch)
		}
		if got := store.Snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("settings changed after rejected patch %v", patch)
		}
	}
	afterData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterData) != string(beforeData) {
		t.Error("settings file changed after rejected patches")
	}
}

func TestUpdateAcceptsUnlimitedCaptureLimits(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"capture": map[string]any{"maxTextMb": 32, "maxImageMb": 200}},
	}); err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot().Clipboard.Capture
	if got.MaxTextMB != 32 || got.MaxImageMB != 200 {
		t.Fatalf("capture limits = %+v", got)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"capture": map[string]any{"maxTextMb": 0, "maxImageMb": 0}},
	}); err != nil {
		t.Fatal(err)
	}
	got = store.Snapshot().Clipboard.Capture
	if got.MaxTextMB != 0 || got.MaxImageMB != 0 {
		t.Fatalf("unlimited capture limits = %+v", got)
	}
}

func TestCaptureKeepAllFormatsPersistsAndDefaultsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"capture": map[string]any{"keepAllFormats": true}},
	}); err != nil {
		t.Fatal(err)
	}
	if !store.Snapshot().Clipboard.Capture.KeepAllFormats {
		t.Fatal("keepAllFormats was not enabled")
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.Snapshot().Clipboard.Capture.KeepAllFormats {
		t.Fatal("keepAllFormats did not survive reload")
	}
	if _, err := reopened.Update(map[string]any{
		"clipboard": map[string]any{"capture": map[string]any{"keepAllFormats": false}},
	}); err != nil {
		t.Fatal(err)
	}
	if reopened.Snapshot().Clipboard.Capture.KeepAllFormats {
		t.Fatal("keepAllFormats was not disabled")
	}

	missing := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(missing, []byte(`{"clipboard":{"capture":{"maxTextMb":8}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy, err := Open(missing)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Snapshot().Clipboard.Capture.KeepAllFormats {
		t.Fatal("missing keepAllFormats did not default to false")
	}
}

func TestUpdateRejectsDuplicateShortcuts(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"openPreference": " alt+c "}}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestConcurrentUpdatesKeepCompleteSettings(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	patches := []map[string]any{
		{"general": map[string]any{"autoStart": true}},
		{"appearance": map[string]any{"theme": "dark"}},
		{"clipboard": map[string]any{"display": map[string]any{"density": "compact"}}},
		{"clipboard": map[string]any{"content": map[string]any{"autoFavorite": true}}},
		{"clipboard": map[string]any{"sensitive": map[string]any{"handling": "skip"}}},
		{"clipboard": map[string]any{"window": map[string]any{"clearFiltersOnOpen": true}}},
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(patches))
	for _, patch := range patches {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Update(patch)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	got := store.Snapshot()
	if !got.General.AutoStart || got.Appearance.Theme != ThemeDark ||
		got.Clipboard.Display.Density != DensityCompact ||
		!got.Clipboard.Content.AutoFavorite ||
		got.Clipboard.Sensitive.Handling != SecretHandlingSkip ||
		!got.Clipboard.Window.ClearFiltersOnOpen {
		t.Errorf("concurrent updates lost fields: %+v", got)
	}
}

func TestChangesNotifiesAndStopsAfterUnsubscribe(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	changes, stop := store.Changes()
	if _, err := store.Update(map[string]any{"appearance": map[string]any{"theme": "dark"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
	case <-time.After(time.Second):
		t.Fatal("no notification after update")
	}
	stop()
	if _, err := store.Update(map[string]any{"appearance": map[string]any{"theme": "light"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
		t.Fatal("notified after unsubscribe")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestWriteIsAtomicAndReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"appearance": map[string]any{"theme": "dark"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temporary file left behind: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parsed Settings
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Appearance.Theme != ThemeDark {
		t.Errorf("theme = %q", parsed.Appearance.Theme)
	}
}

func TestRebaseAndReloadAdoptAnotherSettingsFile(t *testing.T) {
	first := filepath.Join(t.TempDir(), FileName)
	store, err := Open(first)
	if err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), FileName)
	other, err := Open(second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Update(map[string]any{"appearance": map[string]any{"theme": "dark"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Rebase(second); err != nil {
		t.Fatal(err)
	}
	if store.Path() != second || store.Snapshot().Appearance.Theme != ThemeDark {
		t.Fatalf("rebased store = %q, %q", store.Path(), store.Snapshot().Appearance.Theme)
	}
	if _, err := other.Update(map[string]any{"appearance": map[string]any{"theme": "light"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().Appearance.Theme != ThemeLight {
		t.Fatalf("reloaded theme = %q", store.Snapshot().Appearance.Theme)
	}
}
