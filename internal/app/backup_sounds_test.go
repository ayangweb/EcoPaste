package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestBackupMergeRestoresCustomSound(t *testing.T) {
	ctx := t.Context()
	app, rt, model := newSoundTestApp(t)
	db, err := database.Open(filepath.Join(rt.paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rt.db = db
	data, err := sound.BuiltIn.ReadFile("assets/sounds/chime.wav")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "custom.wav")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	applySoundSetting(t, app, model, "sounds.copy.enabled", true)
	applySoundSetting(t, app, model, "sounds.copy.import", path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	want := rt.store.Snapshot().Clipboard.Sounds
	archive := filepath.Join(t.TempDir(), "sounds.ecopastebak")
	if _, err := backup.Export(ctx, backup.Source{
		Database: rt.db, Resources: rt.paths.Resources, Settings: rt.store.Path(), AppVersion: "2.0.0",
	}, archive, backup.ExportOptions{Mode: backup.ModePlain}); err != nil {
		t.Fatal(err)
	}
	applySoundSetting(t, app, model, "sounds.copy.remove", nil)
	applySoundSetting(t, app, model, "sounds.copy.enabled", false)

	mergeAndPreview := func() {
		t.Helper()
		outcome, err := rt.mergeBackup(ctx, archive, "", rt.store)
		if err != nil || outcome.settingsErr != nil {
			t.Fatalf("merge: %v, settings: %v", err, outcome.settingsErr)
		}
		if got := rt.store.Snapshot().Clipboard.Sounds; got != want {
			t.Fatalf("restored sounds = %+v, want %+v", got, want)
		}
		got, err := storage.ReadSound(ctx, rt.paths.Resources, want.Copy.CustomHash)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("restore custom sound: %v", err)
		}
		applySoundSetting(t, app, model, "sounds.copy.preview", nil)
	}
	mergeAndPreview()
	stored := filepath.Join(rt.paths.Resources, storage.SoundDirectory, want.Copy.CustomHash)
	if err := os.WriteFile(stored, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	mergeAndPreview()
	before := rt.sounds.Copy.Load()
	moved, err := rt.changeDataDir(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	applySoundSetting(t, app, model, "sounds.copy.preview", nil)
	if rt.sounds.Copy.Load() == before {
		t.Fatal("moving directories kept the previous sound loader")
	}
	info, err := os.Stat(filepath.Join(moved.Resources, storage.SoundDirectory, want.Copy.CustomHash))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("moved sound permissions: %v, %v", info, err)
	}
}
