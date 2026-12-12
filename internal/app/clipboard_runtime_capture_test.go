package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestCaptureKeepsFileIconsBeforeFirstHistoryList(t *testing.T) {
	stubFullDiskAccess(t, true)
	for _, test := range []struct {
		name string
		dir  bool
	}{
		{name: "note.txt"},
		{name: "folder.png", dir: true},
		{name: "photo.png"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			db, err := database.Open(filepath.Join(root, "clipboard.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			path := filepath.Join(root, test.name)
			if test.dir {
				err = os.Mkdir(path, 0o755)
			} else {
				err = os.WriteFile(path, testPNG(t), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			store := storage.NewFileIconStore(filepath.Join(root, "resources"))
			cache := newFileIconCache(db, store)
			calls := 0
			cache.load = func(string) []byte {
				calls++
				return testPNG(t)
			}
			service := &clipboard.Service{
				DB:             db,
				Settings:       func() settings.Clipboard { return settings.Default().Clipboard },
				CacheFileIcons: cache.Files,
			}
			id, captured, err := service.Capture(ctx, clipboard.Payload{Files: []string{path}}, clipboard.SourceApp{})
			if err != nil || !captured || calls != 1 {
				t.Fatalf("capture accepted=%t, icon loads=%d, err=%v", captured, calls, err)
			}
			name, ok, err := db.FileIcon(ctx, fileIconCacheKey(path, test.dir))
			if err != nil || !ok || !store.Exists(name) {
				t.Fatalf("capture icon = %q, stored=%t, err=%v", name, ok, err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			reopened := newFileIconCache(db, store)
			reopened.load = func(string) []byte {
				t.Error("deleted source was loaded instead of using its capture icon")
				return nil
			}
			model := &historyModel{runtime: &clipboardRuntime{db: db, fileIconCache: reopened}}
			page, err := model.List(ctx, presentation.HistoryQuery{Limit: 10})
			if err != nil || len(page.Items) != 1 || page.Items[0].ID != id {
				t.Fatalf("first history list = %+v, err=%v", page, err)
			}
			row := page.Items[0]
			if len(row.Files) != 1 {
				t.Fatalf("first history file rows = %+v", row.Files)
			}
			file := row.Files[0]
			if !file.Missing || file.IsDir != test.dir || file.Name != test.name || file.IconPath != store.Path(name) {
				t.Errorf("first history file = %+v, want cached icon %q", file, store.Path(name))
			}
		})
	}
}
