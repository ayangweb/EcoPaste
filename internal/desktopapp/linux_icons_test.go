//go:build linux

package desktopapp

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func linuxTestPNG(t *testing.T, edge int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, edge, edge))
	for y := 0; y < edge; y++ {
		for x := 0; x < edge; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 0x80, A: 0x80})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func linuxWriteTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func linuxPNGWidth(t *testing.T, data []byte) int {
	t.Helper()
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	return config.Width
}

func TestLinuxIconIndexSelectsBestPNG(t *testing.T) {
	if got := linuxIconEdge("hicolor/64x64@2/apps/demo.png"); got != 128 {
		t.Fatalf("64x64@2 edge = %d, want 128", got)
	}
	if got := linuxIconEdge("elementary-xfce/apps/96/demo.png"); got != 96 {
		t.Fatalf("elementary-xfce 96 edge = %d, want 96", got)
	}
	if got := linuxIconEdge("scalable/apps/demo.png"); got != linuxIconDefaultEdge {
		t.Fatalf("scalable edge = %d, want %d", got, linuxIconDefaultEdge)
	}

	root := t.TempDir()
	linuxWriteTestFile(t, filepath.Join(root, "hicolor", "32x32", "apps", "demo.png"), linuxTestPNG(t, 8))
	linuxWriteTestFile(t, filepath.Join(root, "hicolor", "64x64", "apps", "demo.png"), linuxTestPNG(t, 16))
	linuxWriteTestFile(t, filepath.Join(root, "hicolor", "128x128", "apps", "demo.png"), linuxTestPNG(t, 20))
	linuxWriteTestFile(t, filepath.Join(root, "hicolor", "48x48", "apps", "hidpi.png"), linuxTestPNG(t, 10))
	linuxWriteTestFile(t, filepath.Join(root, "hicolor", "64x64@2", "apps", "hidpi.png"), linuxTestPNG(t, 12))
	linuxWriteTestFile(t, filepath.Join(root, "hicolor", "scalable", "apps", "svg-only.png"), []byte("<svg/>"))

	index := newLinuxIconIndex([]string{root}, 128)
	if width := linuxPNGWidth(t, index.png("demo")); width != 20 {
		t.Fatalf("demo width = %d, want the 128x128 candidate's 20px image", width)
	}
	if width := linuxPNGWidth(t, index.png("hidpi")); width != 12 {
		t.Fatalf("hidpi width = %d, want the 64x64@2 candidate", width)
	}
	if index.png("svg-only") != nil {
		t.Fatal("SVG-only icon should not be indexed")
	}
}

func TestLinuxIconResolverResolvesDesktopAndFileIcons(t *testing.T) {
	root := t.TempDir()
	iconsRoot := filepath.Join(root, "icons")
	appsRoot := filepath.Join(root, "applications")
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "apps", "org.example.demo.png"), linuxTestPNG(t, 64))
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "apps", "application-x-executable.png"), linuxTestPNG(t, 32))
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "mimetypes", "text-plain.png"), linuxTestPNG(t, 64))
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "places", "folder.png"), linuxTestPNG(t, 64))
	linuxWriteTestFile(t, filepath.Join(appsRoot, "org.example.demo.desktop"), []byte(`[Desktop Entry]
Type=Application
Name=Demo
Exec=/opt/demo/bin/demo %U
Icon=org.example.demo
StartupWMClass=demo-class
[Desktop Action New]
Name=New
Icon=ignored
`))
	linuxWriteTestFile(t, filepath.Join(appsRoot, "absolute.desktop"), []byte(`[Desktop Entry]
Type=Application
Exec=absolute-tool
Icon=`+filepath.Join(iconsRoot, "etc", "absolute.png")+`
`))
	absoluteIcon := filepath.Join(iconsRoot, "etc", "absolute.png")
	linuxWriteTestFile(t, absoluteIcon, linuxTestPNG(t, 48))

	resolver := &linuxIconResolver{
		icons:    newLinuxIconIndex([]string{iconsRoot}, 128),
		desktops: newLinuxDesktopIndex([]string{appsRoot}),
	}
	if width := linuxPNGWidth(t, resolver.AppIcon("org.example.demo", "", 0)); width != 64 {
		t.Fatalf("desktop id icon width = %d, want 64", width)
	}
	if width := linuxPNGWidth(t, resolver.AppIcon("unknown", "demo-class", 0)); width != 64 {
		t.Fatalf("StartupWMClass icon width = %d, want 64", width)
	}
	if width := linuxPNGWidth(t, resolver.AppIcon("absolute-tool", "", 0)); width != 48 {
		t.Fatalf("absolute icon width = %d, want 48", width)
	}
	if width := linuxPNGWidth(t, resolver.AppIcon("no-entry", "no-entry", 0)); width != 32 {
		t.Fatalf("fallback icon width = %d, want 32", width)
	}
	if width := linuxPNGWidth(t, resolver.FileIcon("note.txt", false)); width != 64 {
		t.Fatalf("text file icon width = %d, want 64", width)
	}
	if width := linuxPNGWidth(t, resolver.FileIcon("/tmp", true)); width != 64 {
		t.Fatalf("folder icon width = %d, want 64", width)
	}
	if resolver.FileIcon("unknown.zzz", false) != nil {
		t.Fatal("unknown extension should have no matching test icon")
	}
}

func TestLinuxFileIconNames(t *testing.T) {
	cases := []struct {
		path string
		dir  bool
		want string
	}{
		{path: "note.txt", want: "text-plain"},
		{path: "report.pdf", want: "application-pdf"},
		{path: "photo.png", want: "image-png"},
		{path: "photo.png", want: "image-x-generic"},
		{path: "unknown.zzz", want: "application-x-generic"},
		{path: "/tmp", dir: true, want: "folder"},
	}
	for _, test := range cases {
		if names := linuxFileIconNames(test.path, test.dir); !slices.Contains(names, test.want) {
			t.Errorf("linuxFileIconNames(%q, %v) = %v, want %q", test.path, test.dir, names, test.want)
		}
	}
}

func TestLinuxAppIconCacheStoresAndCaches(t *testing.T) {
	root := t.TempDir()
	store := storage.NewAppIconStore(root)
	cache := newLinuxAppIconCache(store, nil)
	calls := 0
	cache.resolve = func(id, name string, pid int) []byte {
		calls++
		if id == "org.example.Missing" {
			return nil
		}
		return linuxTestPNG(t, 200)
	}
	file := cache.File("org.example.App", "App", 123)
	if file == nil {
		t.Fatal("app icon was not stored")
	}
	storedPath := store.ExistingPath(*file)
	if storedPath == "" {
		t.Fatal("stored app icon file is missing")
	}
	data, err := os.ReadFile(storedPath)
	if err != nil {
		t.Fatal(err)
	}
	if width := linuxPNGWidth(t, data); width != storage.AppIconMaxEdge {
		t.Fatalf("stored app icon width = %d, want %d", width, storage.AppIconMaxEdge)
	}
	again := cache.File("org.example.App", "App", 123)
	if again == nil || *again != *file || calls != 1 {
		t.Fatalf("second lookup = %v, calls = %d, want cached %q", again, calls, *file)
	}
	if missing := cache.File("org.example.Missing", "Missing", 0); missing != nil {
		t.Fatalf("missing app icon = %v, want nil", missing)
	}
	if again := cache.File("org.example.Missing", "Missing", 0); again != nil || calls != 2 {
		t.Fatalf("missing lookup after cache = %v, calls = %d, want nil and 2", again, calls)
	}
}

func TestLinuxFileIconCacheStoresByTypeAndDirectory(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	iconsRoot := filepath.Join(root, "icons")
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "mimetypes", "text-plain.png"), linuxTestPNG(t, 64))
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "places", "folder.png"), linuxTestPNG(t, 64))
	resolver := &linuxIconResolver{icons: newLinuxIconIndex([]string{iconsRoot}, 128)}

	filePath := filepath.Join(root, "note.txt")
	linuxWriteTestFile(t, filePath, []byte("hello"))
	dirPath := filepath.Join(root, "folder")
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	store := storage.NewFileIconStore(filepath.Join(root, "resources"))
	cache := newLinuxFileIconCache(db, store, resolver)
	ctx := context.Background()
	cache.Files(ctx, []clipboard.FileReference{
		{Path: filePath, Exists: true},
		{Path: dirPath, IsDir: true, Exists: true},
		{Path: filepath.Join(root, "gone.txt"), Exists: false},
	})
	if name, ok, err := db.FileIcon(ctx, ".txt"); err != nil || !ok || store.ExistingPath(name) == "" {
		t.Fatalf("cached .txt icon = %q, %v, %v", name, ok, err)
	}
	if name, ok, err := db.FileIcon(ctx, linuxDirectoryIconKey); err != nil || !ok || store.ExistingPath(name) == "" {
		t.Fatalf("cached folder icon = %q, %v, %v", name, ok, err)
	}
	if _, ok, err := db.FileIcon(ctx, ".txt"); err != nil || !ok {
		t.Fatalf("missing source file should not poison .txt cache: %v", err)
	}
	if err := os.Remove(filePath); err != nil {
		t.Fatal(err)
	}
	if cached := cache.Path(ctx, filePath, false); cached == "" {
		t.Fatalf("cached path after source removal is empty")
	}
	missingPath := filepath.Join(root, "no-extension")
	if cached := cache.Path(ctx, missingPath, false); cached != "" {
		t.Fatalf("missing extensionless file icon = %q, want empty", cached)
	}
	if cached := cache.Path(ctx, missingPath, false); cached != "" {
		t.Fatalf("cached missing extensionless file icon = %q, want empty", cached)
	}
	if _, ok, err := db.FileIcon(ctx, linuxFileIconCacheKey(missingPath, false)); err != nil || ok {
		t.Fatalf("missing extensionless file should not be stored: ok=%v err=%v", ok, err)
	}
}

func TestLinuxHistoryIncludesFileIcons(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	iconsRoot := filepath.Join(root, "icons")
	linuxWriteTestFile(t, filepath.Join(iconsRoot, "hicolor", "64x64", "mimetypes", "text-plain.png"), linuxTestPNG(t, 64))
	resolver := &linuxIconResolver{icons: newLinuxIconIndex([]string{iconsRoot}, 128)}
	fileIcons := storage.NewFileIconStore(filepath.Join(root, "resources"))
	fileCache := newLinuxFileIconCache(db, fileIcons, resolver)
	history := newLinuxHistory(db, store, storage.NewImageStore(filepath.Join(root, "resources")), storage.NewAppIconStore(filepath.Join(root, "resources")), fileCache)

	filePath := filepath.Join(root, "doc.txt")
	linuxWriteTestFile(t, filePath, []byte("document"))
	fileTypes := "f"
	summary := "doc.txt"
	ctx := context.Background()
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind:        database.KindFiles,
		Content:     filePath,
		ContentHash: database.Hash(database.KindFiles, filePath),
		Summary:     &summary,
		FileTypes:   &fileTypes,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || len(page.Items[0].Files) != 1 || page.Items[0].Files[0].IconPath == "" {
		t.Fatalf("history file icon = %+v, want one icon", page.Items)
	}
	if _, err := os.Stat(page.Items[0].Files[0].IconPath); err != nil {
		t.Fatalf("history icon path: %v", err)
	}
	preview, err := history.Preview(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != 1 || preview.FileList.Files[0].IconPath == "" {
		t.Fatalf("preview file icon = %+v, want one icon", preview.FileList)
	}
}
