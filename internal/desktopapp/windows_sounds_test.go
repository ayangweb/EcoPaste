//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func newWindowsSoundTest(t *testing.T, audio bool) (*nsgotest.App, *aboutTestEnv, *desktopSettings, *core.Scope) {
	t.Helper()
	env := newAboutTestEnv(t)
	durations := make(map[string]time.Duration)
	for _, effect := range []string{"tap", "drop", "chime"} {
		data, err := sound.BuiltIn.ReadFile("assets/sounds/" + effect + ".wav")
		if err != nil {
			t.Fatal(err)
		}
		durations[string(data)] = 200 * time.Millisecond
	}
	config := &desktopSettings{store: env.store, dataDir: func() string { return env.paths.Root }}
	var root *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		root = cx
		sounds := newDesktopSounds(cx, env.store, env.paths.Resources)
		env.runtime.setSounds(sounds)
		config.sounds = sounds
	},
		nsgotest.Environment(core.Environment{Audio: audio}),
		func(app *nsgotest.App) { app.AudioDurations = durations },
	)
	app.Settle()
	return app, env, config, root
}

func applyWindowsSound(t *testing.T, app *nsgotest.App, config *desktopSettings, path string, value any) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- config.Apply(path, value) }()
	var result error
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case result = <-done:
			return true
		default:
			return false
		}
	})
	app.Settle()
	return result
}

func TestDesktopSoundSettingsAndPlayback(t *testing.T) {
	app, env, config, _ := newWindowsSoundTest(t, true)
	env.runtime.triggerSound(sound.Copy)
	app.Settle()
	if len(app.Sounds) != 0 {
		t.Fatal("disabled sounds should not be decoded")
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.enabled", true); err != nil {
		t.Fatal(err)
	}
	if len(app.Sounds) != 1 || len(app.Sounds[0].Plays) != 0 {
		t.Fatal("enabling copy did not prepare one silent clip")
	}
	tap := app.Sounds[0]
	for range 100 {
		env.runtime.triggerSound(sound.Copy)
	}
	app.Settle()
	if len(tap.Plays) != 1 {
		t.Fatalf("burst played %d times", len(tap.Plays))
	}
	env.runtime.triggerSound(sound.Paste)
	app.Settle()
	if len(app.Sounds) != 1 || len(tap.Plays) != 1 {
		t.Fatal("disabled paste entered the graph")
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.preview", nil); err != nil {
		t.Fatal(err)
	}
	if len(tap.Plays) != 2 {
		t.Fatalf("preview did not play the copy sound: %d", len(tap.Plays))
	}
	if err := applyWindowsSound(t, app, config, "sounds.paste.enabled", true); err != nil {
		t.Fatal(err)
	}
	if len(app.Sounds) != 2 {
		t.Fatalf("loaded sounds = %d, want 2", len(app.Sounds))
	}
	drop := app.Sounds[1]
	if err := applyWindowsSound(t, app, config, "sounds.paste.preview", nil); err != nil {
		t.Fatal(err)
	}
	if len(drop.Plays) != 1 {
		t.Fatal("paste preview did not play the paste sound")
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.effect", "chime"); err != nil {
		t.Fatal(err)
	}
	if !tap.Unloaded || len(drop.Plays) != 1 {
		t.Fatal("switching copy sound affected the wrong buffer")
	}
	loaded := config.Load()
	if !loaded.CopySound.Enabled || loaded.CopySound.Effect != "chime" || !loaded.PasteSound.Enabled || loaded.PasteSound.Effect != "drop" {
		t.Fatalf("loaded sound settings = %+v / %+v", loaded.CopySound, loaded.PasteSound)
	}
	if err := applyWindowsSound(t, app, config, "sounds.paste.enabled", false); err != nil {
		t.Fatal(err)
	}
	if !drop.Unloaded {
		t.Fatal("disabling paste did not release its sound")
	}
	for range 10 {
		env.runtime.triggerSound(sound.Paste)
	}
	app.Settle()
	if len(drop.Plays) != 1 {
		t.Fatal("disabled paste still played")
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.bogus", nil); err == nil {
		t.Fatal("expected unknown sound command to fail")
	}
}

func TestWindowsSoundImportValidationAndRemove(t *testing.T) {
	app, env, config, _ := newWindowsSoundTest(t, true)
	app.AudioDurations["short"] = time.Second
	app.AudioDurations["long"] = sound.MaxDuration + time.Millisecond
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.m4a")
	write := func(name string, data []byte) string {
		t.Helper()
		target := filepath.Join(dir, name)
		if err := os.WriteFile(target, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return target
	}
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"sounds.copy", "sounds.paste"} {
		if err := applyWindowsSound(t, app, config, action+".enabled", true); err != nil {
			t.Fatal(err)
		}
		if err := applyWindowsSound(t, app, config, action+".import", path); err != nil {
			t.Fatal(err)
		}
	}
	saved := env.store.Snapshot().Clipboard.Sounds
	if saved.Copy != saved.Paste || saved.Copy.Effect != settings.SoundCustom || saved.Copy.CustomName != "custom.m4a" || saved.Copy.CustomHash == "" {
		t.Fatalf("imported sounds = %+v / %+v", saved.Copy, saved.Paste)
	}
	if data, err := storage.ReadSound(ctx, env.paths.Resources, saved.Copy.CustomHash); err != nil || string(data) != "short" {
		t.Fatalf("stored custom sound = %q, %v", data, err)
	}
	cases := []struct {
		name string
		data []byte
		want i18n.Key
	}{
		{name: "invalid.m4a", data: []byte("invalid"), want: i18n.ErrorSoundDecode},
		{name: "long.m4a", data: []byte("long"), want: i18n.ErrorSoundDecode},
		{name: "note.txt", data: []byte("short"), want: i18n.ErrorSoundFile},
		{name: "large.wav", data: bytes.Repeat([]byte{'x'}, storage.MaxSoundBytes+1), want: i18n.ErrorSoundSize},
	}
	for _, tc := range cases {
		target := write(tc.name, tc.data)
		err := applyWindowsSound(t, app, config, "sounds.copy.import", target)
		if err == nil || err.Error() != i18n.T(tc.want) {
			t.Fatalf("import %s: %v, want %s", tc.name, err, i18n.T(tc.want))
		}
		if got := env.store.Snapshot().Clipboard.Sounds; got != saved {
			t.Fatalf("failed import %s changed settings: %+v", tc.name, got)
		}
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.remove", nil); err != nil {
		t.Fatal(err)
	}
	afterCopyRemove := env.store.Snapshot().Clipboard.Sounds
	if afterCopyRemove.Copy.Effect != settings.SoundTap || afterCopyRemove.Copy.CustomName != "" || afterCopyRemove.Copy.CustomHash != "" {
		t.Fatalf("copy fallback = %+v", afterCopyRemove.Copy)
	}
	if afterCopyRemove.Paste != saved.Paste {
		t.Fatal("removing copy custom sound affected paste")
	}
	if _, err := storage.ReadSound(ctx, env.paths.Resources, saved.Copy.CustomHash); err != nil {
		t.Fatalf("shared custom file was removed too early: %v", err)
	}
	if err := applyWindowsSound(t, app, config, "sounds.paste.remove", nil); err != nil {
		t.Fatal(err)
	}
	afterPasteRemove := env.store.Snapshot().Clipboard.Sounds
	if afterPasteRemove.Paste.Effect != settings.SoundDrop || afterPasteRemove.Paste.CustomName != "" || afterPasteRemove.Paste.CustomHash != "" {
		t.Fatalf("paste fallback = %+v", afterPasteRemove.Paste)
	}
	if _, err := storage.ReadSound(ctx, env.paths.Resources, saved.Copy.CustomHash); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unused custom file was retained: %v", err)
	}
	if err := applyWindowsSound(t, app, config, "sounds.paste.import", path); err != nil {
		t.Fatal(err)
	}
	latest := env.store.Snapshot().Clipboard.Sounds.Paste
	if err := storage.RemoveSound(ctx, env.paths.Resources, latest.CustomHash); err != nil {
		t.Fatal(err)
	}
	if err := applyWindowsSound(t, app, config, "sounds.paste.effect", "tap"); err != nil {
		t.Fatal(err)
	}
	if err := applyWindowsSound(t, app, config, "sounds.paste.effect", "custom"); err == nil || err.Error() != i18n.T(i18n.ErrorSoundMissing) {
		t.Fatalf("missing custom sound selection = %v", err)
	}
	if got := env.store.Snapshot().Clipboard.Sounds.Paste.Effect; got != settings.SoundTap {
		t.Fatalf("effect after missing custom selection = %q", got)
	}
}

func TestWindowsSoundReloadReconfiguresAndCleansCustomClip(t *testing.T) {
	app, env, config, _ := newWindowsSoundTest(t, true)
	app.AudioDurations["short"] = time.Second
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "custom.m4a")
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.enabled", true); err != nil {
		t.Fatal(err)
	}
	if err := applyWindowsSound(t, app, config, "sounds.copy.import", path); err != nil {
		t.Fatal(err)
	}
	app.WaitUntil(2*time.Second, func() bool {
		loaded := 0
		for _, clip := range app.Sounds {
			if !clip.Unloaded {
				loaded++
			}
		}
		return loaded == 1
	})
	var oldClip *nsgotest.Sound
	for _, clip := range app.Sounds {
		if !clip.Unloaded {
			oldClip = clip
		}
	}
	previous := env.store.Snapshot().Clipboard.Sounds
	if _, err := env.store.Update(map[string]any{"clipboard": map[string]any{"sounds": map[string]any{
		"copy":  map[string]any{"enabled": true, "effect": "tap", "customName": "", "customHash": ""},
		"paste": map[string]any{"enabled": true, "effect": "drop", "customName": "", "customHash": ""},
	}}}); err != nil {
		t.Fatal(err)
	}
	sounds := env.runtime.sounds.Load()
	if sounds == nil {
		t.Fatal("runtime has no sound player")
	}
	sounds.Reload(ctx, previous)
	app.Settle()
	if !oldClip.Unloaded {
		t.Fatal("reload kept the old custom clip loaded")
	}
	if _, err := storage.ReadSound(ctx, env.paths.Resources, previous.Copy.CustomHash); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reload kept the replaced custom file: %v", err)
	}
	app.WaitUntil(2*time.Second, func() bool {
		loaded := 0
		for _, clip := range app.Sounds {
			if !clip.Unloaded {
				loaded++
			}
		}
		return loaded == 2
	})
	var reloaded []*nsgotest.Sound
	for _, clip := range app.Sounds {
		if !clip.Unloaded {
			reloaded = append(reloaded, clip)
		}
	}
	if len(reloaded) != 2 {
		t.Fatalf("reloaded sounds = %d, want 2", len(reloaded))
	}
	env.runtime.triggerSound(sound.Copy)
	app.Settle()
	if len(reloaded[0].Plays)+len(reloaded[1].Plays) != 1 {
		t.Fatalf("copy play after reload = %d/%d", len(reloaded[0].Plays), len(reloaded[1].Plays))
	}
	env.runtime.triggerSound(sound.Paste)
	app.Settle()
	if len(reloaded[0].Plays) != 1 || len(reloaded[1].Plays) != 1 {
		t.Fatalf("reloaded clips plays = %d/%d", len(reloaded[0].Plays), len(reloaded[1].Plays))
	}
}

func TestWindowsSoundPreviewUnavailable(t *testing.T) {
	app, _, config, _ := newWindowsSoundTest(t, false)
	if err := applyWindowsSound(t, app, config, "sounds.copy.enabled", true); err != nil {
		t.Fatal(err)
	}
	err := applyWindowsSound(t, app, config, "sounds.copy.preview", nil)
	if err == nil || err.Error() != i18n.T(i18n.ErrorSoundPreview) {
		t.Fatalf("preview without audio = %v", err)
	}
}

func TestWindowsSoundOnlyAfterSuccessfulClipboardActions(t *testing.T) {
	app, env, config, root := newWindowsSoundTest(t, true)
	for _, action := range []string{"sounds.copy.enabled", "sounds.paste.enabled"} {
		if err := applyWindowsSound(t, app, config, action, true); err != nil {
			t.Fatal(err)
		}
	}
	if len(app.Sounds) != 2 {
		t.Fatalf("loaded sounds = %d, want 2", len(app.Sounds))
	}
	copyClip, pasteClip := app.Sounds[0], app.Sounds[1]
	ctx := t.Context()
	env.source.set(clipboard.Payload{Text: "sample"}, clipboard.SourceApp{})
	captured, err := env.runtime.watcher.Poll(ctx)
	if err != nil || !captured {
		t.Fatalf("capture clipboard = %v, %v", captured, err)
	}
	app.Settle()
	if len(copyClip.Plays) != 1 || len(pasteClip.Plays) != 0 {
		t.Fatalf("capture plays = %d/%d", len(copyClip.Plays), len(pasteClip.Plays))
	}
	app.Advance(100 * time.Millisecond)
	page, err := env.db.Page(ctx, database.Query{Limit: 1})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("captured item = %d, %v", len(page.Items), err)
	}
	id := page.Items[0].ID
	history := &windowsHistory{
		db: env.db, store: env.store, images: env.images,
		runtime: env.runtime, changed: env.runtime.changed,
	}
	if err := history.Copy(ctx, "missing", false); err == nil {
		t.Fatal("expected missing history item copy failure")
	}
	app.Settle()
	if len(copyClip.Plays) != 1 {
		t.Fatal("failed copy played a sound")
	}
	if err := history.Copy(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	if len(copyClip.Plays) != 2 || len(pasteClip.Plays) != 0 {
		t.Fatalf("history copy plays = %d/%d", len(copyClip.Plays), len(pasteClip.Plays))
	}
	originalSend := sendPaste
	t.Cleanup(func() { sendPaste = originalSend })
	var pasteErr error
	sendPaste = func() error {
		return pasteErr
	}
	restored := 0
	history.onPaste = func(ctx context.Context) error {
		return hideAndPaste(ctx, root, nil, func() { restored++ }, func() { env.runtime.triggerSound(sound.Paste) })
	}
	paste := func() error {
		result := make(chan error, 1)
		go func() { result <- history.Paste(ctx, id) }()
		var err error
		done := false
		app.WaitUntil(4*time.Second, func() bool {
			select {
			case err = <-result:
				done = true
				return true
			default:
				return false
			}
		})
		if !done {
			t.Fatal("paste did not finish")
		}
		return err
	}
	if err := paste(); err != nil {
		t.Fatal(err)
	}
	app.Settle()
	if len(pasteClip.Plays) != 1 || restored != 0 {
		t.Fatalf("successful paste plays = %d, restored = %d", len(pasteClip.Plays), restored)
	}
	pasteErr = errors.New("send failed")
	if err := paste(); err == nil || !strings.Contains(err.Error(), "send failed") {
		t.Fatalf("failed paste error = %v", err)
	}
	app.Settle()
	if len(pasteClip.Plays) != 1 {
		t.Fatal("failed paste played a sound")
	}
	if restored != 1 {
		t.Fatalf("restored panel calls = %d, want 1", restored)
	}
}
