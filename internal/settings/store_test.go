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

	"github.com/ayangweb/EcoPaste/internal/capture"
)

func TestOpenCreatesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot()
	if got.Shortcuts.OpenClipboard != "Alt+C" {
		t.Errorf("open clipboard = %q", got.Shortcuts.OpenClipboard)
	}
	if got.Clipboard.Display.Density != DensityStandard {
		t.Errorf("density = %q", got.Clipboard.Display.Density)
	}
	if !reflect.DeepEqual(got.Clipboard.Capture.Order, capture.DefaultOrder()) {
		t.Errorf("capture order = %v", got.Clipboard.Capture.Order)
	}
	if !got.Clipboard.Content.ConfirmDelete {
		t.Error("delete confirmation default is off")
	}
	if got.Clipboard.Sensitive.Handling != SecretHandlingMask {
		t.Errorf("sensitive handling = %q", got.Clipboard.Sensitive.Handling)
	}
	if got.Appearance.Language != LanguageAuto {
		t.Errorf("default language = %q", got.Appearance.Language)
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
	if got.Clipboard.Display.Density != DensityStandard {
		t.Errorf("density default lost: %q", got.Clipboard.Display.Density)
	}
	if got.Clipboard.Window.Position != PositionFollowCursor || !got.Clipboard.Window.RestoreSelection {
		t.Errorf("window defaults lost: %+v", got.Clipboard.Window)
	}
	if !reflect.DeepEqual(got.Clipboard.Capture.Order, capture.DefaultOrder()) {
		t.Errorf("capture order default lost: %v", got.Clipboard.Capture.Order)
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
		`"confirmDelete"`,
		`"density"`,
		`"restoreSelection"`,
		`"handling"`,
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
		"general": map[string]any{"autoStart": true},
		"clipboard": map[string]any{
			"display": map[string]any{"density": "compact"},
			"sensitive": map[string]any{
				"handling": "show",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !next.General.AutoStart || next.Clipboard.Display.Density != DensityCompact ||
		next.Clipboard.Sensitive.Handling != SecretHandlingShow {
		t.Errorf("updated settings = %+v", next)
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
		{"clipboard": map[string]any{"sensitive": map[string]any{"handling": "hide"}}},
		{"clipboard": map[string]any{"window": map[string]any{"position": "locked"}}},
		{"clipboard": map[string]any{"content": map[string]any{"autoPaste": "tripleClick"}}},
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
		{"clipboard": map[string]any{"content": map[string]any{"copyPlain": true}}},
		{"clipboard": map[string]any{"sensitive": map[string]any{"handling": "skip"}}},
		{"clipboard": map[string]any{"window": map[string]any{"restoreSelection": false}}},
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
		!got.Clipboard.Content.CopyPlain ||
		got.Clipboard.Sensitive.Handling != SecretHandlingSkip ||
		got.Clipboard.Window.RestoreSelection {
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

func TestCaptureOrderUpdateAndValidation(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.Update(map[string]any{"clipboard": map[string]any{
		"capture": map[string]any{"order": []any{"text", "files"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []capture.Kind{capture.Text, capture.Files}
	if !reflect.DeepEqual(next.Clipboard.Capture.Order, want) {
		t.Fatalf("updated order = %v", next.Clipboard.Capture.Order)
	}
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{
		"capture": map[string]any{"order": []any{"text", "unknown"}},
	}}); err == nil {
		t.Fatal("invalid capture order was accepted")
	}
	if got := store.Snapshot().Clipboard.Capture.Order; !reflect.DeepEqual(got, want) {
		t.Fatalf("order changed after rejected update: %v", got)
	}
}

func TestCaptureOrderResultsDoNotAliasStore(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := store.Snapshot()
	snapshot.Clipboard.Capture.Order[0] = capture.Text
	if got := store.Snapshot().Clipboard.Capture.Order[0]; got != capture.Files {
		t.Fatalf("snapshot aliased store: %q", got)
	}
	updated, err := store.Update(map[string]any{"appearance": map[string]any{"theme": "dark"}})
	if err != nil {
		t.Fatal(err)
	}
	updated.Clipboard.Capture.Order[0] = capture.HTML
	if got := store.Snapshot().Clipboard.Capture.Order[0]; got != capture.Files {
		t.Fatalf("update result aliased store: %q", got)
	}
}
