package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNoteDisplayDefaultsAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"clipboard":{"content":{"autoFavorite":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if content := store.Snapshot().Clipboard.Content; content.NoteDisplay != NoteDisplayHover || !content.AutoFavorite {
		t.Fatalf("omitted mode = %+v", content)
	}
	for _, mode := range []NoteDisplay{NoteDisplayBoth, NoteDisplayHover, NoteDisplayOnly} {
		if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"noteDisplay": mode}}}); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := reopened.Snapshot().Clipboard.Content; got.NoteDisplay != mode || !got.AutoFavorite {
			t.Fatalf("reopened content = %+v; want mode %q with autoFavorite retained", got, mode)
		}
	}
}

func TestNoteDisplayRejectsInvalidModesWithoutChangingSettings(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	before := store.Snapshot()
	for _, mode := range []any{"", "sideways", true, 1, []string{"both"}} {
		if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"noteDisplay": mode}}}); err == nil {
			t.Fatalf("accepted invalid mode %v", mode)
		}
		if store.Snapshot() != before {
			t.Fatal("invalid mode changed settings")
		}
	}
}
