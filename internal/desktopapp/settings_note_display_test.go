package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestDesktopNoteDisplaySettingsPersistAndNotify(t *testing.T) {
	if got := (&desktopSettings{}).Load().NoteDisplay; got != string(settings.NoteDisplayHover) {
		t.Fatalf("default note display = %q", got)
	}
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	var displays []presentation.PanelDisplay
	config.onChanged = func() { displays = append(displays, historyDisplay(store.Snapshot().Clipboard)) }
	for index, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
		if err := config.Apply("content.noteDisplay", string(mode)); err != nil {
			t.Fatal(err)
		}
		if values := config.Load(); values.NoteDisplay != string(mode) {
			t.Fatalf("loaded note display = %q, want %q", values.NoteDisplay, mode)
		}
		reopened, err := settings.Open(store.Path())
		if err != nil {
			t.Fatal(err)
		}
		if got := reopened.Snapshot().Clipboard.Content.NoteDisplay; got != mode {
			t.Fatalf("persisted note display = %q, want %q", got, mode)
		}
		if len(displays) != index+1 {
			t.Fatalf("display change notifications = %d, want %d", len(displays), index+1)
		}
		if display := displays[index]; display.NoteDisplay != mode {
			t.Fatalf("live panel note display = %q, want %q", display.NoteDisplay, mode)
		}
	}
	if err := config.Apply("content.noteDisplay", "unknown"); err == nil {
		t.Fatal("invalid note display was accepted")
	}
	if values := config.Load(); values.NoteDisplay != string(settings.NoteDisplayOnly) {
		t.Fatal("failed apply changed the current display setting")
	}
	if len(displays) != 3 {
		t.Fatalf("display change notifications = %d, want 3", len(displays))
	}
}
