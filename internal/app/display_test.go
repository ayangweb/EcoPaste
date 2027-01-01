package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestDensityPresetsMapToListMetrics(t *testing.T) {
	for _, test := range []struct {
		density settings.Density
		display presentation.PanelDisplay
	}{
		{settings.DensityCompact, presentation.PanelDisplay{TextMaxLines: 1, ImageMaxHeight: 40, FileMaxCount: 2, NoteDisplay: settings.NoteDisplayHover}},
		{settings.DensityStandard, presentation.PanelDisplay{TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3, NoteDisplay: settings.NoteDisplayHover}},
		{settings.DensityComfortable, presentation.PanelDisplay{TextMaxLines: 5, ImageMaxHeight: 100, FileMaxCount: 4, NoteDisplay: settings.NoteDisplayHover}},
	} {
		store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{"display": map[string]any{"density": string(test.density)}},
		}); err != nil {
			t.Fatal(err)
		}
		got := (&historyModel{store: store}).PanelOptions().Display
		if got != test.display {
			t.Errorf("density %q display = %+v, want %+v", test.density, got, test.display)
		}
	}
}

func TestPanelOptionsReadSettings(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{
			"content": map[string]any{
				"autoPaste":   string(settings.AutoPasteSingleClickCopy),
				"noteDisplay": string(settings.NoteDisplayBoth),
			},
			"display": map[string]any{"density": string(settings.DensityCompact)},
		},
		"shortcuts": map[string]any{
			"window": map[string]any{
				"paste":  map[string]any{"enabled": true, "keys": "Alt+J"},
				"delete": map[string]any{"enabled": false, "keys": "Backspace"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	options := (&historyModel{store: store}).PanelOptions()
	if !options.Behavior.SingleClick || options.Behavior.DoubleClick || options.Behavior.Paste {
		t.Errorf("panel click options = %+v", options.Behavior)
	}
	if options.Display != (presentation.PanelDisplay{
		TextMaxLines: 1, ImageMaxHeight: 40, FileMaxCount: 2, NoteDisplay: settings.NoteDisplayBoth,
	}) {
		t.Errorf("panel display options = %+v", options.Display)
	}
	if !options.Shortcuts.PasteEnabled || options.Shortcuts.Paste != "Alt+J" {
		t.Errorf("panel paste shortcut = enabled %v keys %q", options.Shortcuts.PasteEnabled, options.Shortcuts.Paste)
	}
	if options.Shortcuts.DeleteEnabled || options.Shortcuts.Delete != "Backspace" {
		t.Errorf("panel delete shortcut = enabled %v keys %q", options.Shortcuts.DeleteEnabled, options.Shortcuts.Delete)
	}
}

func BenchmarkHistoryPanelOptionReads(b *testing.B) {
	store, err := settings.Open(filepath.Join(b.TempDir(), settings.FileName))
	if err != nil {
		b.Fatal(err)
	}
	model := &historyModel{store: store}
	b.Run("four snapshots", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			for range 4 {
				model.clipboardConfig()
			}
		}
	})
	b.Run("combined snapshot", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			model.PanelOptions()
		}
	})
}

func TestHistoryItemHonorsDensityFileCount(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"display": map[string]any{
			"density":    string(settings.DensityCompact),
			"timeFormat": string(settings.TimeFormatAbsolute),
		}},
	}); err != nil {
		t.Fatal(err)
	}
	model := &historyModel{
		store: store,
		runtime: &clipboardRuntime{
			db:     db,
			images: storage.NewImageStore(filepath.Join(root, "resources")),
		},
	}
	item := database.Item{
		Kind:    database.KindFiles,
		Content: "/tmp/a.txt\n/tmp/b.txt\n/tmp/c.txt\n/tmp/d.txt",
	}
	row := model.historyItem(context.Background(), item, model.clipboardConfig())
	if row.Title != "a.txt、b.txt 等 4 项" {
		t.Errorf("title = %q", row.Title)
	}
	if row.TimeFormat != settings.TimeFormatAbsolute {
		t.Errorf("time format = %q, want %q", row.TimeFormat, settings.TimeFormatAbsolute)
	}
}
