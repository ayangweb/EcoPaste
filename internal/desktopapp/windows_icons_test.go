//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testIconPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 0x33, G: 0x66, B: 0xcc, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWindowsAppIconCacheResolvesOncePerPath(t *testing.T) {
	store := storage.NewAppIconStore(t.TempDir())
	data := testIconPNG(t)
	loads := 0
	cache := newWindowsAppIconCache(store)
	cache.load = func(path string) []byte {
		loads++
		if path == `C:\Apps\Editor.exe` {
			return data
		}
		return nil
	}

	first := cache.File(`C:\Apps\Editor.exe`)
	if first == nil || *first == "" {
		t.Fatal("Editor.exe icon was not resolved")
	}
	if !store.Exists(*first) {
		t.Fatalf("stored icon %q does not exist", *first)
	}
	second := cache.File(`C:\Apps\Editor.exe`)
	if second == nil || *second != *first {
		t.Fatalf("cached icon = %v, want %q", second, *first)
	}
	if loads != 1 {
		t.Fatalf("load calls after two resolutions = %d, want 1", loads)
	}

	if got := cache.File(`C:\Apps\NoIcon.exe`); got != nil {
		t.Fatalf("missing icon resolved to %q", *got)
	}
	if got := cache.File(`C:\Apps\NoIcon.exe`); got != nil {
		t.Fatalf("cached missing icon resolved to %q", *got)
	}
	if loads != 2 {
		t.Fatalf("load calls after missing icon = %d, want 2", loads)
	}
	if got := (*windowsAppIconCache)(nil).File(`C:\Apps\Editor.exe`); got != nil {
		t.Fatalf("nil cache resolved to %q", *got)
	}
}

func TestWindowsAppIconCacheReloadsMissingStoredFile(t *testing.T) {
	store := storage.NewAppIconStore(t.TempDir())
	data := testIconPNG(t)
	loads := 0
	cache := newWindowsAppIconCache(store)
	cache.load = func(string) []byte {
		loads++
		return data
	}

	first := cache.File(`C:\Apps\Editor.exe`)
	if first == nil || *first == "" {
		t.Fatal("Editor.exe icon was not resolved")
	}
	if err := os.Remove(store.Path(*first)); err != nil {
		t.Fatal(err)
	}
	second := cache.File(`C:\Apps\Editor.exe`)
	if second == nil || *second != *first {
		t.Fatalf("reloaded icon = %v, want %q", second, *first)
	}
	if !store.Exists(*second) {
		t.Fatalf("reloaded icon %q does not exist", *second)
	}
	if loads != 2 {
		t.Fatalf("load calls after missing stored file = %d, want 2", loads)
	}
}

func TestWindowsHistoryResolvesSourceAppIcon(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resources := filepath.Join(dir, "resources")
	appIcons := storage.NewAppIconStore(resources)
	iconName, err := appIcons.StorePNG(testIconPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	editor := `C:\Apps\Editor.exe`
	if err := db.EnsureApp(ctx, editor, "Editor", &iconName); err != nil {
		t.Fatal(err)
	}
	gone := `C:\Apps\Gone.exe`
	missingIcon := "missing-icon.png"
	if err := db.EnsureApp(ctx, gone, "Gone", &missingIcon); err != nil {
		t.Fatal(err)
	}

	created := time.Now().Add(-time.Hour).UTC()
	firstSummary, secondSummary := "from editor", "from gone"
	if _, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, Content: "from editor body", Summary: &firstSummary,
		SourceAppID: &editor, CreatedAt: created, UpdatedAt: created,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, Content: "from gone body", Summary: &secondSummary,
		SourceAppID: &gone, CreatedAt: created.Add(time.Minute), UpdatedAt: created.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	history := &windowsHistory{
		db: db, store: store, images: storage.NewImageStore(resources),
		appIcons: appIcons,
	}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	byTitle := make(map[string]presentation.HistoryItem, len(page.Items))
	for _, item := range page.Items {
		byTitle[item.Title] = item
	}
	want := appIcons.Path(iconName)
	if got := byTitle["from editor"].SourceAppIcon; got != want {
		t.Fatalf("Editor SourceAppIcon = %q, want %q", got, want)
	}
	if got := byTitle["from gone"].SourceAppIcon; got != "" {
		t.Fatalf("Gone SourceAppIcon = %q, want empty fallback", got)
	}
	rows := presentation.HistoryRows(page.Items)
	for _, row := range rows {
		if row.ID == byTitle["from editor"].ID && row.SourceIconPath != want {
			t.Fatalf("row SourceIconPath = %q, want %q", row.SourceIconPath, want)
		}
		if row.ID == byTitle["from gone"].ID && row.SourceIconPath != "" {
			t.Fatalf("Gone row SourceIconPath = %q, want empty", row.SourceIconPath)
		}
	}
}
