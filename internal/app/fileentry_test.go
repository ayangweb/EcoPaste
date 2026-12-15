package app

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestDescribeFileEntries(t *testing.T) {
	root := t.TempDir()
	textPath := filepath.Join(root, "notes.txt")
	imagePath := filepath.Join(root, "photo.PNG")
	folderPath := filepath.Join(root, "folder")
	missingDirPath := filepath.Join(root, "gone")
	for path, data := range map[string]string{textPath: "hello", imagePath: "png"} {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}
	types := "f,f,d,d"
	entries := describeFileEntries([]string{textPath, imagePath, folderPath, missingDirPath}, &types, 10)
	if len(entries) != 4 {
		t.Fatalf("entries = %d", len(entries))
	}
	if !entries[0].Exists || entries[0].IsDir || entries[0].IsImage || entries[0].Size != 5 {
		t.Errorf("text entry = %+v", entries[0])
	}
	if !entries[1].Exists || !entries[1].IsImage || entries[1].Name != "photo.PNG" {
		t.Errorf("image entry = %+v", entries[1])
	}
	if !entries[2].Exists || !entries[2].IsDir {
		t.Errorf("folder entry = %+v", entries[2])
	}
	if entries[3].Exists || !entries[3].IsDir {
		t.Errorf("missing folder entry = %+v", entries[3])
	}
	missingPaths := []string{filepath.Join(root, "gone-file"), filepath.Join(root, "gone-folder")}
	missingTypes := "f,d"
	missingEntries := describeFileEntries(missingPaths, &missingTypes, 10)
	if missingEntries[0].IsDir || !missingEntries[1].IsDir {
		t.Errorf("missing entries lost their type hints: %+v", missingEntries)
	}
	if got := fileEntryLabel(entries[0]); got != "TXT" {
		t.Errorf("text label = %q", got)
	}
	if got := fileEntryLabel(entries[1]); got != "图片" {
		t.Errorf("image label = %q", got)
	}
	if got := fileEntryLabel(entries[2]); got != "文件夹" {
		t.Errorf("folder label = %q", got)
	}
	if got := fileEntryLabel(entries[3]); got != "已丢失" {
		t.Errorf("missing label = %q", got)
	}
	if got := fileSummary(entries[:1], 1); got != "TXT · 5 B" {
		t.Errorf("single summary = %q", got)
	}
	if got := fileSummary(entries, 4); got != "4 项 · 1 项已丢失" {
		t.Errorf("multi summary = %q", got)
	}
}

func BenchmarkDescribeFileEntriesMissing(b *testing.B) {
	root := b.TempDir()
	paths := make([]string, filePreviewEntryLimit)
	for index := range paths {
		paths[index] = filepath.Join(root, "missing", strings.Repeat("x", index+1))
	}
	types := strings.Repeat("f,", len(paths)-1) + "f"
	b.ResetTimer()
	for range b.N {
		describeFileEntries(paths, &types, filePreviewEntryLimit)
	}
}

func TestFilePreviewMode(t *testing.T) {
	stubFullDiskAccess(t, true)
	root := t.TempDir()
	imagePath := filepath.Join(root, "photo.png")
	writeTestImage(t, imagePath)
	model, id := filePreviewModel(t, []string{imagePath}, "f")
	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ImagePath != imagePath {
		t.Errorf("image path = %q", preview.ImagePath)
	}
	if preview.Title != i18n.T(i18n.PreviewTitleFiles) || !strings.Contains(preview.Meta, "图片 · ") {
		t.Errorf("preview = %+v", preview)
	}
}

func TestFilePreviewUnreadableImageFallsBackToText(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not restrict root")
	}
	stubFullDiskAccess(t, true)
	root := t.TempDir()
	imagePath := filepath.Join(root, "photo.png")
	writeTestImage(t, imagePath)
	if err := os.Chmod(imagePath, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(imagePath, 0o644) })
	model, id := filePreviewModel(t, []string{imagePath}, "f")
	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ImagePath != "" {
		t.Errorf("unreadable image used preview path %q", preview.ImagePath)
	}
	if preview.NeedsFullDiskAccess {
		t.Error("authorized unreadable file reported missing Full Disk Access")
	}
	if preview.Title != i18n.T(i18n.PreviewTitleFiles) || !strings.Contains(preview.Text, imagePath) {
		t.Errorf("preview = %+v", preview)
	}
}

func TestFilePreviewListMarksMissingEntries(t *testing.T) {
	root := t.TempDir()
	textPath := filepath.Join(root, "notes.txt")
	missingPath := filepath.Join(root, "gone.txt")
	if err := os.WriteFile(textPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	model, id := filePreviewModel(t, []string{textPath, missingPath}, "f,f")
	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ImagePath != "" {
		t.Errorf("multi-file preview used image path %q", preview.ImagePath)
	}
	if preview.Title != i18n.T(i18n.PreviewTitleFiles) || !strings.Contains(preview.Meta, "2 项 · 1 项已丢失") {
		t.Errorf("preview = %+v", preview)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != 2 {
		t.Fatalf("preview file list = %+v", preview.FileList)
	}
	if file := preview.FileList.Files[0]; file.Name != "notes.txt" || file.Path != textPath ||
		file.Detail != "TXT · 5 B" || file.Missing {
		t.Errorf("first preview file = %+v", file)
	}
	if file := preview.FileList.Files[1]; file.Name != "gone.txt" || file.Path != missingPath ||
		file.Detail != "已丢失" || !file.Missing {
		t.Errorf("missing preview file = %+v", file)
	}
	for _, want := range []string{"notes.txt", textPath, "TXT · 5 B", missingPath, "已丢失"} {
		if !strings.Contains(preview.Text, want) {
			t.Errorf("preview text missing %q:\n%s", want, preview.Text)
		}
	}
}

func TestFilePreviewSingleNonImage(t *testing.T) {
	root := t.TempDir()
	textPath := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(textPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	model, id := filePreviewModel(t, []string{textPath}, "f")
	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ImagePath != "" || preview.Title != i18n.T(i18n.PreviewTitleFiles) {
		t.Errorf("preview = %+v", preview)
	}
	if !strings.Contains(preview.Text, textPath) || !strings.Contains(preview.Text, "TXT · 5 B") {
		t.Errorf("preview text = %q", preview.Text)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != 1 ||
		preview.FileList.Files[0].Name != "notes.txt" || preview.FileList.Files[0].Detail != "TXT · 5 B" {
		t.Errorf("preview file list = %+v", preview.FileList)
	}
}

func TestFilePreviewFileListCarriesCachedIcon(t *testing.T) {
	root := t.TempDir()
	textPath := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(textPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	model, id := filePreviewModel(t, []string{textPath}, "f")
	cache := newFileIconCache(model.runtime.db, storage.NewFileIconStore(filepath.Join(root, "resources")))
	cache.load = func(string) []byte { return testPNG(t) }
	model.runtime.fileIconCache = cache

	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != 1 || preview.FileList.Files[0].IconPath == "" {
		t.Fatalf("preview file list = %+v, want a cached file icon", preview.FileList)
	}
}

func TestFilePreviewFileListMarksTruncatedTail(t *testing.T) {
	root := t.TempDir()
	paths := make([]string, filePreviewEntryLimit+2)
	for index := range paths {
		paths[index] = filepath.Join(root, fmt.Sprintf("%d.txt", index))
	}
	types := strings.Repeat("f,", len(paths)-1) + "f"
	model, id := filePreviewModel(t, paths, types)

	preview, err := model.Preview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != filePreviewEntryLimit {
		t.Fatalf("preview file list length = %d", len(preview.FileList.Files))
	}
	if want := i18n.Tf(i18n.FilePreviewTruncated, filePreviewEntryLimit, len(paths)); preview.FileList.Note != want {
		t.Errorf("preview file note = %q, want %q", preview.FileList.Note, want)
	}
}

func TestHistoryFileRowPreviewsReadableImage(t *testing.T) {
	stubFullDiskAccess(t, true)
	root := t.TempDir()
	imagePath := filepath.Join(root, "photo.png")
	writeTestImage(t, imagePath)
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cache := newFileIconCache(db, storage.NewFileIconStore(filepath.Join(root, "resources")))
	cache.load = func(string) []byte { return testPNG(t) }
	model := &historyModel{runtime: &clipboardRuntime{db: db, fileIconCache: cache}}
	row := model.historyItem(context.Background(), database.Item{
		Kind:    database.KindFiles,
		Content: imagePath,
	}, model.clipboardConfig())
	if row.ImagePath != imagePath || row.ImageWidth != 2 || row.ImageHeight != 3 {
		t.Errorf("row image = %q %dx%d", row.ImagePath, row.ImageWidth, row.ImageHeight)
	}
	if len(row.Files) != 1 {
		t.Fatalf("image row lost fallback metadata: %+v", row.Files)
	}
	file := row.Files[0]
	if file.Name != "photo.png" || !file.IsImage || file.IsDir || file.Missing || file.IconPath == "" {
		t.Errorf("image fallback metadata = %+v", file)
	}
	if err := os.Remove(imagePath); err != nil {
		t.Fatal(err)
	}
	if got := cache.Path(context.Background(), imagePath, false); got != file.IconPath {
		t.Errorf("image fallback icon after deletion = %q, want %q", got, file.IconPath)
	}
}

func TestHistoryFileRowFallsBackForUnreadableImage(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not restrict root")
	}
	stubFullDiskAccess(t, true)
	root := t.TempDir()
	imagePath := filepath.Join(root, "photo.png")
	writeTestImage(t, imagePath)
	if err := os.Chmod(imagePath, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(imagePath, 0o644) })
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	model := &historyModel{runtime: &clipboardRuntime{db: db}}
	row := model.historyItem(context.Background(), database.Item{
		Kind:    database.KindFiles,
		Content: imagePath,
	}, model.clipboardConfig())
	if row.ImagePath != "" {
		t.Errorf("unreadable image used preview path %q", row.ImagePath)
	}
	if row.NeedsFullDiskAccess {
		t.Error("authorized unreadable file reported missing Full Disk Access")
	}
	if len(row.Files) != 1 {
		t.Fatalf("files = %+v, want one file entry", row.Files)
	}
	entry := row.Files[0]
	if entry.Name != "photo.png" || !entry.IsImage || entry.IsDir || entry.Missing {
		t.Errorf("file entry = %+v", entry)
	}
}

func TestFileImageFollowsFullDiskAccessChanges(t *testing.T) {
	setGranted := stubFullDiskAccess(t, false)
	imagePath := filepath.Join(t.TempDir(), "photo.png")
	writeTestImage(t, imagePath)
	model, id := filePreviewModel(t, []string{imagePath}, "f")
	ctx := context.Background()
	for _, test := range []struct {
		name    string
		granted bool
	}{
		{"denied", false},
		{"granted", true},
		{"revoked", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			setGranted(test.granted)
			page, err := model.List(ctx, presentation.HistoryQuery{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 || page.Items[0].ID != id {
				t.Fatalf("file page = %+v", page)
			}
			row := page.Items[0]
			preview, err := model.Preview(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if row.NeedsFullDiskAccess != !test.granted || preview.NeedsFullDiskAccess != !test.granted {
				t.Errorf("permission recovery flags: row=%t preview=%t, granted=%t", row.NeedsFullDiskAccess, preview.NeedsFullDiskAccess, test.granted)
			}
			if test.granted {
				if row.ImagePath != imagePath || row.ImageWidth != 2 || row.ImageHeight != 3 || len(row.Files) != 1 {
					t.Errorf("authorized row = %+v", row)
				}
				if preview.ImagePath != imagePath {
					t.Errorf("authorized preview path = %q", preview.ImagePath)
				}
				return
			}
			if row.ImagePath != "" || row.ImageWidth != 0 || row.ImageHeight != 0 || len(row.Files) != 1 {
				t.Fatalf("unauthorized row = %+v", row)
			}
			if row.Title != "photo.png" || !strings.HasPrefix(row.FileSummary, "图片 · ") {
				t.Errorf("unauthorized file metadata = %q, %q", row.Title, row.FileSummary)
			}
			file := row.Files[0]
			if file.Name != "photo.png" || !file.IsImage || file.IsDir || file.Missing {
				t.Errorf("unauthorized file entry = %+v", file)
			}
			if preview.ImagePath != "" || !strings.Contains(preview.Text, imagePath) {
				t.Errorf("unauthorized preview = %+v", preview)
			}
		})
	}
}

func TestFilePermissionRecoveryMatchesImagePaths(t *testing.T) {
	stubFullDiskAccess(t, false)
	root := t.TempDir()
	imagePath := filepath.Join(root, "photo.png")
	textPath := filepath.Join(root, "notes.txt")
	folderPath := filepath.Join(root, "folder.png")
	writeTestImage(t, imagePath)
	if err := os.WriteFile(textPath, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folderPath, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name        string
		paths       []string
		types       string
		needsAccess bool
	}{
		{"text", []string{textPath}, "f", false},
		{"unavailable image metadata", []string{filepath.Join(root, "missing.png")}, "f", true},
		{"folder with image suffix", []string{folderPath}, "d", false},
		{"unavailable folder metadata", []string{filepath.Join(root, "missing-folder.png")}, "d", false},
		{"multiple images", []string{imagePath, imagePath}, "f,f", false},
		{"image and text", []string{imagePath, textPath}, "f,f", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			model, id := filePreviewModel(t, test.paths, test.types)
			page, err := model.List(context.Background(), presentation.HistoryQuery{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			preview, err := model.Preview(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 1 || page.Items[0].NeedsFullDiskAccess != test.needsAccess || preview.NeedsFullDiskAccess != test.needsAccess {
				t.Fatalf("permission recovery flags: page=%+v preview=%+v, want needsAccess=%t", page, preview, test.needsAccess)
			}
		})
	}
}

func stubFullDiskAccess(t *testing.T, granted bool) func(bool) {
	t.Helper()
	previous := fullDiskAccessGranted
	fullDiskAccessGranted = func() bool { return granted }
	t.Cleanup(func() { fullDiskAccessGranted = previous })
	return func(value bool) { granted = value }
}

func TestHistoryFileRowKeepsMissingStateOutOfName(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	missingPath := filepath.Join(root, "gone.pdf")
	model := &historyModel{runtime: &clipboardRuntime{db: db}}
	row := model.historyItem(context.Background(), database.Item{
		Kind:    database.KindFiles,
		Content: missingPath,
	}, model.clipboardConfig())
	if row.Title != "gone.pdf" || row.FileSummary != "已丢失" || len(row.Files) != 1 ||
		row.Files[0].Name != "gone.pdf" || !row.Files[0].Missing {
		t.Errorf("row = %+v", row)
	}
}

func filePreviewModel(t *testing.T, files []string, types string) (*historyModel, string) {
	t.Helper()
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
	id, _, err := db.Upsert(context.Background(), &database.Item{
		Kind:      database.KindFiles,
		Content:   strings.Join(files, "\n"),
		FileTypes: &types,
	})
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{runtime: &clipboardRuntime{db: db}, store: store}
	return model, id
}

// writeTestImage writes a small valid PNG so the rows exercise the real
// image decoder instead of an extension-only check.
func writeTestImage(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
}
