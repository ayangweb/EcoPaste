package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyNoteDisplayMapsHoverPreference(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    NoteDisplay
	}{
		{"omitted", `{}`, NoteDisplayHover},
		{"hover enabled", `{"showOriginalPreview":true}`, NoteDisplayHover},
		{"hover disabled", `{"showOriginalPreview":false}`, NoteDisplayOnly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			data := `{"clipboard":{"capture":{"text":true},"content":` + tc.content + `}}`
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := MigrateLegacyFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Migrated {
				t.Fatal("1.x settings were not imported")
			}
			store, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := store.Snapshot().Clipboard.Content.NoteDisplay; got != tc.want {
				t.Fatalf("note display = %q, want %q", got, tc.want)
			}
		})
	}
}
