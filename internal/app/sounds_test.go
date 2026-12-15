package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func newSoundTestApp(t *testing.T) (*nsgotest.App, *clipboardRuntime, *settingsModel) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("uses the headless audio platform")
	}
	paths, err := storage.Resolve(t.TempDir(), storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	durations := make(map[string]time.Duration)
	for _, effect := range []string{"tap", "drop", "chime"} {
		data, err := builtInSounds.ReadFile("assets/sounds/" + effect + ".wav")
		if err != nil {
			t.Fatal(err)
		}
		durations[string(data)] = 200 * time.Millisecond
	}
	rt := &clipboardRuntime{ctx: t.Context(), paths: paths, store: store}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		rt.sounds = newSoundPlayer(cx)
		rt.sounds.configure(store.Snapshot().Clipboard.Sounds, paths.Resources, false)
	}, nsgotest.Environment(core.Environment{Audio: true}), func(a *nsgotest.App) {
		a.AudioDurations = durations
	})
	wiring := &settingsWiring{store: store, runtime: func() *clipboardRuntime { return rt }}
	return app, rt, wiring.newModel()
}

func applySoundSetting(t *testing.T, app *nsgotest.App, model *settingsModel, path string, value any) {
	t.Helper()
	if err := runSettingsWorker(t, app, func() error { return model.Apply(path, value) }); err != nil {
		t.Fatalf("apply %s: %v", path, err)
	}
	app.Settle()
}

func TestSoundSelectionAndBurstPlayback(t *testing.T) {
	app, rt, model := newSoundTestApp(t)
	rt.sounds.trigger(copySound)
	rt.sounds.trigger(pasteSound)
	app.Settle()
	if len(app.Sounds) != 0 {
		t.Fatal("disabled sounds should not get decoded")
	}
	applySoundSetting(t, app, model, "sounds.copy.enabled", true)
	rt.sounds.trigger(pasteSound)
	app.Settle()
	if len(app.Sounds) != 1 || len(app.Sounds[0].Plays) != 0 {
		t.Fatal("enabling copy also enabled paste or played automatically")
	}
	tap := app.Sounds[0]
	for range 100 {
		rt.sounds.trigger(copySound)
	}
	app.Settle()
	rt.sounds.trigger(copySound)
	app.Settle()
	if len(tap.Plays) != 1 {
		t.Fatalf("burst played %d times", len(tap.Plays))
	}
	applySoundSetting(t, app, model, "sounds.paste.enabled", true)
	applySoundSetting(t, app, model, "sounds.paste.preview", nil)
	drop := app.Sounds[1]
	if len(drop.Plays) != 1 || !tap.Playbacks[0].Ended {
		t.Fatal("preview did not replace the previous playback")
	}
	applySoundSetting(t, app, model, "sounds.copy.effect", "chime")
	if !tap.Unloaded || drop.Playbacks[0].Ended {
		t.Fatal("switching copy sound affected the wrong buffer")
	}
	applySoundSetting(t, app, model, "sounds.paste.enabled", false)
	rt.sounds.trigger(pasteSound)
	rt.sounds.trigger(copySound)
	app.Settle()
	if !drop.Unloaded || len(drop.Plays) != 1 || len(app.Sounds[2].Plays) != 1 {
		t.Fatal("disabled paste did not stop or copy no longer played")
	}
}

func TestSoundImportValidationAndSharedFiles(t *testing.T) {
	app, rt, model := newSoundTestApp(t)
	app.AudioDurations["short"] = time.Second
	app.AudioDurations["long"] = maxSoundDuration + time.Millisecond
	path := filepath.Join(t.TempDir(), "custom.m4a")
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("short")
	for _, action := range []string{"sounds.copy", "sounds.paste"} {
		applySoundSetting(t, app, model, action+".enabled", true)
		applySoundSetting(t, app, model, action+".import", path)
	}
	saved := rt.store.Snapshot().Clipboard.Sounds
	if saved.Copy != saved.Paste || saved.Copy.Effect != settings.SoundCustom || saved.Copy.CustomName != "custom.m4a" {
		t.Fatal("expected both actions to reference the imported file")
	}
	for _, data := range []string{"invalid", "long"} {
		write(data)
		err := runSettingsWorker(t, app, func() error { return model.Apply("sounds.copy.import", path) })
		if err == nil || err.Error() != i18n.T(i18n.ErrorSoundDecode) || rt.store.Snapshot().Clipboard.Sounds != saved {
			t.Fatalf("replacing with %s sound: %v", data, err)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	applySoundSetting(t, app, model, "sounds.copy.effect", "chime")
	applySoundSetting(t, app, model, "sounds.copy.remove", nil)
	if rt.store.Snapshot().Clipboard.Sounds.Copy.Effect != settings.SoundChime {
		t.Fatal("removing a saved custom sound changed the active preset")
	}
	rt.sounds.configure(rt.store.Snapshot().Clipboard.Sounds, rt.paths.Resources, true)
	applySoundSetting(t, app, model, "sounds.paste.preview", nil)
	if err := storage.RemoveSound(t.Context(), rt.paths.Resources, saved.Paste.CustomHash); err != nil {
		t.Fatal(err)
	}
	rt.sounds.configure(rt.store.Snapshot().Clipboard.Sounds, rt.paths.Resources, true)
	err := runSettingsWorker(t, app, func() error { return model.Apply("sounds.paste.preview", nil) })
	if err == nil || err.Error() != i18n.T(i18n.ErrorSoundMissing) {
		t.Fatalf("preview of missing file: %v", err)
	}
	write("short")
	applySoundSetting(t, app, model, "sounds.paste.import", path)
	applySoundSetting(t, app, model, "sounds.paste.preview", nil)
	applySoundSetting(t, app, model, "sounds.paste.remove", nil)
	if _, err := storage.ReadSound(t.Context(), rt.paths.Resources, saved.Paste.CustomHash); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unused file was retained: %v", err)
	}
}

func TestSoundOnlyAfterSuccessfulClipboardAction(t *testing.T) {
	app, rt, model := newSoundTestApp(t)
	applySoundSetting(t, app, model, "sounds.copy.enabled", true)
	applySoundSetting(t, app, model, "sounds.paste.enabled", true)
	db, err := database.Open(filepath.Join(rt.paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	writer := &recordingWriter{}
	rt.db = db
	rt.service = &clipboard.Service{DB: db, Writer: writer}
	history := newHistoryModel(rt, rt.store)
	trusted, post := inputTrusted, postPaste
	inputTrusted = func() bool { return true }
	t.Cleanup(func() { inputTrusted, postPaste = trusted, post })
	check := func(copyPlays, pastePlays int) {
		t.Helper()
		app.Settle()
		if copyCount, pasteCount := len(app.Sounds[0].Plays), len(app.Sounds[1].Plays); copyCount != copyPlays || pasteCount != pastePlays {
			t.Fatalf("copy/paste counts %d/%d, want %d/%d", copyCount, pasteCount, copyPlays, pastePlays)
		}
		app.Advance(100 * time.Millisecond)
	}
	ctx := t.Context()
	payload := clipboard.Payload{Text: "sample"}
	rt.capture(ctx, clipboard.Payload{}, clipboard.SourceApp{}, true)
	check(0, 0)
	rt.capture(ctx, payload, clipboard.SourceApp{}, true)
	check(1, 0)
	rt.capture(ctx, payload, clipboard.SourceApp{}, false)
	check(1, 0)
	rt.capture(ctx, payload, clipboard.SourceApp{}, true)
	check(2, 0)
	id, _, err := rt.service.Capture(ctx, payload, clipboard.SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	writer.err = errors.New("write failed")
	if _, err := history.Copy(ctx, id); err == nil {
		t.Fatal("expected copy failure")
	}
	check(2, 0)
	writer.err = nil
	if _, err := history.CopyPlain(ctx, id); err != nil {
		t.Fatal(err)
	}
	check(3, 0)
	if paste, _, err := history.Activate(ctx, id); err != nil || !paste {
		t.Fatalf("prepare paste: %v", err)
	}
	check(3, 0)
	postPaste = func() error { return errors.New("send failed") }
	if err := history.SendPaste(); err == nil {
		t.Fatal("expected paste failure")
	}
	check(3, 0)
	postPaste = func() error { return nil }
	if err := history.SendPaste(); err != nil {
		t.Fatal(err)
	}
	check(3, 1)
}
