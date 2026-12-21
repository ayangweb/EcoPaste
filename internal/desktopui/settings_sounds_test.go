package desktopui

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type soundApplyCall struct {
	path  string
	value any
}

func TestApplySoundSettingValueFallsBackByAction(t *testing.T) {
	values := presentation.SettingsValues{
		CopySound:  presentation.SoundSettings{Enabled: true, Effect: "custom", CustomName: "copy.mp3"},
		PasteSound: presentation.SoundSettings{Enabled: true, Effect: "custom", CustomName: "paste.mp3"},
	}
	removed := applySettingValue(values, "sounds.paste.remove", nil)
	if removed.PasteSound.Effect != "drop" || removed.PasteSound.CustomName != "" {
		t.Fatalf("paste fallback = %+v", removed.PasteSound)
	}
	if removed.CopySound != values.CopySound {
		t.Fatalf("removing paste changed copy: %+v", removed.CopySound)
	}
	imported := applySettingValue(values, "sounds.copy.import", filepath.Join("Sounds", "new.wav"))
	if imported.CopySound.Effect != "custom" || imported.CopySound.CustomName != "new.wav" {
		t.Fatalf("imported copy = %+v", imported.CopySound)
	}
	toggled := applySettingValue(values, "sounds.paste.enabled", false)
	if toggled.PasteSound.Enabled || !toggled.CopySound.Enabled {
		t.Fatalf("toggled enabled = %+v / %+v", toggled.CopySound, toggled.PasteSound)
	}
}

func TestSettingsSoundsMatchMacOSLayoutAndActions(t *testing.T) {
	calls := make(chan soundApplyCall, 16)
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US",
		CopySound:  presentation.SoundSettings{Enabled: true, Effect: "tap"},
		PasteSound: presentation.SoundSettings{Enabled: false, Effect: "drop"},
	}}
	settingsModel.applyFn = func(path string, value any) {
		calls <- soundApplyCall{path: path, value: value}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-interaction")
	for _, key := range []i18n.Key{
		i18n.SettingsSounds, i18n.SettingsCopySound, i18n.SettingsPasteSound,
	} {
		app.WaitFor("text:"+i18n.T(key)+" >> nth=0", 2*time.Second)
	}
	revealSettingsInfo(t, app, "settings-info-sounds", i18n.T(i18n.SettingsSoundsHint))
	app.WaitFor("id:settings-sounds-copy-effect", 2*time.Second)
	app.WaitFor("id:settings-sounds-copy-preview", 2*time.Second)
	if app.Exists("id:settings-sounds-paste-effect") || app.Exists("id:settings-sounds-paste-preview") {
		t.Fatal("disabled paste sound showed effect or preview controls")
	}
	app.WaitFor("id:settings-sounds-paste-enabled", 2*time.Second)

	waitCall := func(path string, value any) {
		t.Helper()
		var got soundApplyCall
		app.WaitUntil(2*time.Second, func() bool {
			select {
			case got = <-calls:
				return true
			default:
				return false
			}
		})
		if got.path != path || got.value != value {
			t.Fatalf("apply call = %+v, want %s %v", got, path, value)
		}
		app.Settle()
	}

	// Enabling paste reveals its menu and preview button, mirroring macOS.
	app.Press("id:settings-sounds-paste-enabled")
	waitCall("sounds.paste.enabled", true)
	app.WaitFor("id:settings-sounds-paste-effect", 2*time.Second)
	app.WaitFor("id:settings-sounds-paste-preview", 2*time.Second)

	app.Press("id:settings-sounds-copy-effect")
	app.WaitFor("id:settings-sounds-copy-chime", 2*time.Second)
	app.Press("id:settings-sounds-copy-chime")
	waitCall("sounds.copy.effect", "chime")
	app.WaitFor("id:settings-sounds-copy-effect >> text:"+i18n.T(i18n.SettingsSoundChime), 2*time.Second)

	app.Press("id:settings-sounds-copy-preview")
	waitCall("sounds.copy.preview", nil)

	// Importing through the menu sends the chosen absolute path to the backend.
	soundPath := filepath.Join(t.TempDir(), "My Sound.wav")
	app.PickFiles = func(r nsgotest.FilePick) []core.File {
		return []core.File{{Name: "My Sound.wav", Path: soundPath}}
	}
	app.Press("id:settings-sounds-copy-effect")
	app.WaitFor("id:settings-sounds-copy-import", 2*time.Second)
	app.Press("id:settings-sounds-copy-import")
	waitCall("sounds.copy.import", soundPath)
	app.WaitFor("id:settings-sounds-copy-effect >> text:My Sound.wav", 2*time.Second)
	if len(app.FilePicks) != 1 {
		t.Fatalf("file picks = %d, want 1", len(app.FilePicks))
	}
	pick := app.FilePicks[0]
	if pick.Limit != 1 || pick.Title != i18n.T(i18n.SettingsSoundChoose) || !slices.Contains(pick.Types, ".wav") || !slices.Contains(pick.Types, ".m4a") || !slices.Contains(pick.Types, ".flac") {
		t.Fatalf("sound picker options = %+v", pick)
	}

	// Selecting the imported sound and removing it follow macOS' menu choices.
	app.Press("id:settings-sounds-copy-effect")
	app.WaitFor("id:settings-sounds-copy-custom", 2*time.Second)
	app.WaitFor("id:settings-sounds-copy-remove", 2*time.Second)
	app.Press("id:settings-sounds-copy-custom")
	waitCall("sounds.copy.effect", "custom")
	app.WaitFor("id:settings-sounds-copy-effect >> text:My Sound.wav", 2*time.Second)

	app.Press("id:settings-sounds-copy-effect")
	app.WaitFor("id:settings-sounds-copy-remove", 2*time.Second)
	app.Press("id:settings-sounds-copy-remove")
	waitCall("sounds.copy.remove", nil)
	app.WaitFor("id:settings-sounds-copy-effect >> text:"+i18n.T(i18n.SettingsSoundTap), 2*time.Second)

	// A cancelled picker leaves the saved sound untouched.
	app.PickFiles = nil
	app.Press("id:settings-sounds-copy-effect")
	app.WaitFor("id:settings-sounds-copy-import", 2*time.Second)
	app.Press("id:settings-sounds-copy-import")
	app.WaitUntil(2*time.Second, func() bool { return len(app.FilePicks) == 2 })
	app.Settle()
	select {
	case extra := <-calls:
		t.Fatalf("cancelled picker applied %+v", extra)
	default:
	}

	// Sound failures show their localized reason in a toast.
	settingsModel.applyErr = errors.New("preview unavailable")
	app.Press("id:settings-sounds-copy-preview")
	waitCall("sounds.copy.preview", nil)
	app.WaitFor("text:preview unavailable", 2*time.Second)
}
