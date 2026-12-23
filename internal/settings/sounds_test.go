package settings

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSoundSettingsPersistIndependently(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults := Sounds{Copy: Sound{Effect: SoundTap}, Paste: Sound{Effect: SoundDrop}}
	if got := store.Snapshot().Clipboard.Sounds; got != defaults {
		t.Fatalf("unexpected sound defaults: %+v", got)
	}
	update := func(changes map[string]any) Sounds {
		t.Helper()
		next, err := store.Update(map[string]any{"clipboard": map[string]any{"sounds": changes}})
		if err != nil {
			t.Fatal(err)
		}
		return next.Clipboard.Sounds
	}
	custom := Sound{Enabled: true, Effect: SoundCustom, CustomName: "轻响.M4A", CustomHash: strings.Repeat("ab", 32)}
	if got := update(map[string]any{"copy": custom}); got.Copy != custom || got.Paste != defaults.Paste {
		t.Fatalf("copy change = %+v", got)
	}
	update(map[string]any{"paste": map[string]any{"enabled": true}})
	update(map[string]any{"copy": map[string]any{"enabled": false, "effect": SoundChime}})
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	custom.Enabled, custom.Effect = false, SoundChime
	want := Sounds{Copy: custom, Paste: Sound{Enabled: true, Effect: SoundDrop}}
	if got := reopened.Snapshot().Clipboard.Sounds; got != want {
		t.Fatalf("reopened sounds = %+v, want %+v", got, want)
	}

	// Backups merge decoded JSON, so empty custom fields must be present to clear a previous import.
	encoded, err := json.Marshal(defaults)
	if err != nil {
		t.Fatal(err)
	}
	var patch map[string]any
	if err := json.Unmarshal(encoded, &patch); err != nil {
		t.Fatal(err)
	}
	if got := update(patch); got != defaults {
		t.Fatalf("restored sounds = %+v, want %+v", got, defaults)
	}
}

func TestSoundSettingsRejectInvalidReferences(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	for _, sound := range []Sound{
		{Effect: "unknown"},
		{Effect: SoundCustom},
		{Effect: SoundTap, CustomName: "tone.wav"},
		{Effect: SoundDrop, CustomHash: hash},
		{Effect: SoundCustom, CustomName: "../tone.wav", CustomHash: hash},
		{Effect: SoundCustom, CustomName: "tone.wav", CustomHash: strings.ToUpper(hash)},
		{Effect: SoundCustom, CustomName: "tone.wav", CustomHash: "../other"},
	} {
		next := Default()
		next.Clipboard.Sounds.Paste = sound
		if err := store.Replace(next); err == nil || !reflect.DeepEqual(store.Snapshot(), Default()) {
			t.Errorf("accepted invalid sound %+v", sound)
		}
	}
}
