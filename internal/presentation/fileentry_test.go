package presentation

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

func BenchmarkIsImageFile(b *testing.B) {
	paths := []string{"/tmp/photo.PNG", "/tmp/notes.txt", "/tmp/archive.tar.gz", "/tmp/clip.webp"}
	for i := 0; i < b.N; i++ {
		for _, path := range paths {
			_ = IsImageFile(path)
		}
	}
}

func BenchmarkFilePreviewText(b *testing.B) {
	entries := make([]FileEntry, 8)
	for i := range entries {
		entries[i] = FileEntry{
			Path:   filepath.Join("/tmp", "folder", fmt.Sprintf("file-%d.png", i)),
			Name:   fmt.Sprintf("file-%d.png", i),
			Exists: true, IsImage: true, Size: 123456,
		}
	}
	for i := 0; i < b.N; i++ {
		if FilePreviewText(entries, 12) == "" {
			b.Fatal("expected preview text")
		}
	}
}

func TestDescribeFileEntriesAndSummaries(t *testing.T) {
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
	entries := DescribeFileEntries([]string{textPath, imagePath, folderPath, missingDirPath}, &types, 10)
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
	if got := FileEntryLabel(entries[0]); got != "TXT" {
		t.Errorf("text label = %q", got)
	}
	if got := FileEntryLabel(entries[1]); got != i18n.T(i18n.KindImage) {
		t.Errorf("image label = %q", got)
	}
	if got := FileEntryLabel(entries[2]); got != i18n.T(i18n.FileFolder) {
		t.Errorf("folder label = %q", got)
	}
	if got := FileEntryLabel(entries[3]); got != i18n.T(i18n.FileMissing) {
		t.Errorf("missing label = %q", got)
	}
	if got := FileEntryDetail(entries[0]); got != "TXT · 5 B" {
		t.Errorf("single detail = %q", got)
	}
	if got := FileSummary(entries[:1], 1); got != "TXT · 5 B" {
		t.Errorf("single summary = %q", got)
	}
	if got, want := FileSummary(entries, 4), i18n.Tf(i18n.FileSummaryCount, 4)+i18n.Tf(i18n.FileSummaryMissing, 1); got != want {
		t.Errorf("multi summary = %q, want %q", got, want)
	}
	text := FilePreviewText(entries[:2], 3)
	if !strings.Contains(text, "notes.txt · TXT · 5 B") || !strings.Contains(text, textPath) {
		t.Errorf("preview text = %q", text)
	}
	if !strings.Contains(text, i18n.Tf(i18n.FilePreviewTruncated, 2, 3)) {
		t.Errorf("preview text missing truncation note: %q", text)
	}
	if !IsImageFile(imagePath) || IsImageFile(textPath) {
		t.Errorf("image detection = (%v, %v)", IsImageFile(imagePath), IsImageFile(textPath))
	}
	limited := DescribeFileEntries([]string{textPath, imagePath, folderPath}, &types, 2)
	if len(limited) != 2 || limited[1].Name != "photo.PNG" {
		t.Errorf("limited entries = %+v", limited)
	}
}
