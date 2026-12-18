package desktopui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func writePanelFileIcon(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "icon.png")
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{R: 0x30, G: 0x80, B: 0xd0, A: 0xff})
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPanelShowsFileRowsAndPreviewList(t *testing.T) {
	iconPath := writePanelFileIcon(t)
	rowFiles := []presentation.HistoryFile{
		{Name: "notes.txt", Path: `C:\work\notes.txt`, Detail: "TXT · 5 B", IconPath: iconPath},
		{Name: "folder", Path: `C:\work\folder`, Detail: "Folder", IsDir: true},
		{Name: "gone.txt", Path: `C:\work\gone.txt`, Detail: "Missing", Missing: true},
	}
	history := &fakeHistory{
		items: []presentation.HistoryItem{{
			ID:            "files",
			Kind:          "files",
			Title:         "notes.txt · folder · gone.txt",
			SourceAppIcon: iconPath,
			CreatedAt:     time.Now(),
			Files:         rowFiles,
		}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "files",
			Title:   "3 Files",
			Meta:    "3 items",
			FileList: &presentation.FilePreviewList{
				Files: rowFiles[:2],
				Note:  "Showing the first 2 of 3 items.",
			},
		},
	}
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc"}}
	model := Model{History: history, Settings: settings, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:folder", 2*time.Second)
	assertNoIconBackdrop(t, app.WaitFor("id:history-file-icon-files-0", 2*time.Second))
	assertNoIconBackdrop(t, app.WaitFor("id:history-source-icon-files", 2*time.Second))
	for _, label := range []string{"notes.txt", "folder", "gone.txt"} {
		if !app.Exists("text:" + label) {
			t.Fatalf("file row %q was not rendered", label)
		}
	}
	app.Press("text:folder")
	app.Key("space")
	app.WaitFor("text:TXT · 5 B", 2*time.Second)
	app.WaitFor("text:Showing the first 2 of 3 items.", 2*time.Second)
	assertNoIconBackdrop(t, app.WaitFor("id:preview-file-icon-0", 2*time.Second))
	history.mu.Lock()
	previewed := history.previewedID
	history.mu.Unlock()
	if previewed != "files" {
		t.Fatalf("preview requested for %q, want files", previewed)
	}
}
