package desktopapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryNoteDisplayPreservesContentAndMasking(t *testing.T) {
	file := filepath.Join(t.TempDir(), "original.txt")
	if err := os.WriteFile(file, []byte("original file"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := json.Marshal([]string{file})
	if err != nil {
		t.Fatal(err)
	}
	note, summary, sensitive, color := "Shared note", "Original text", "Protected fixture text", "#FF3B30"
	htmlKind, colorKind := database.SubHTML, database.SubColor
	width, height := int64(32), int64(24)
	for _, tc := range []struct {
		name  string
		entry database.Item
		title string
	}{
		{"text", database.Item{Kind: database.KindText, Content: summary, Summary: &summary}, summary},
		{"color", database.Item{Kind: database.KindText, SubKind: &colorKind, Content: color, Summary: &color}, color},
		{"masked-rich-text", database.Item{Kind: database.KindText, SubKind: &htmlKind, Content: "<b>Protected fixture text</b>", SearchText: &sensitive, Summary: &sensitive, IsSensitive: true}, clipboard.MaskSecret(sensitive)},
		{"image", database.Item{Kind: database.KindImage, Content: "original.png", Width: &width, Height: &height}, ""},
		{"files", database.Item{Kind: database.KindFiles, Content: string(files)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := tc.entry
			entry.Note = &note
			cfg := settings.Default().Clipboard
			baseline := historyRow(entry, cfg, historyDisplay(cfg), nil, nil, nil, nil, nil)
			preview := historyPreview(&entry, cfg, nil, nil, nil)
			for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
				cfg.Content.NoteDisplay = mode
				row := historyRow(entry, cfg, historyDisplay(cfg), nil, nil, nil, nil, nil)
				if !reflect.DeepEqual(row, baseline) || row.Note != note {
					t.Fatal("note display changed the original row contract")
				}
				if tc.title != "" && row.Title != tc.title {
					t.Fatal("row does not contain the expected original or masked title")
				}
				gotPreview := historyPreview(&entry, cfg, nil, nil, nil)
				if !reflect.DeepEqual(gotPreview, preview) {
					t.Fatal("note display changed the content preview")
				}
				if entry.IsSensitive && (gotPreview.Text != clipboard.MaskSecret(sensitive) || gotPreview.RichText != "") {
					t.Fatal("note display exposed sensitive content")
				}
			}
		})
	}
}
