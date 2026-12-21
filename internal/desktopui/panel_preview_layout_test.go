package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPreviewPopoverTypographyAndFileRowsMatchMacOS(t *testing.T) {
	title := "A deliberately long preview title that must stay on a single line instead of wrapping"
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "files", Kind: "files", Title: "Row heading", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "files",
			Title:   title,
			Meta:    "2 items · a deliberately long metadata line that must stay on one line",
			FileList: &presentation.FilePreviewList{
				Files: []presentation.HistoryFile{
					{Name: "alpha.txt", Detail: "TXT · 5 B"},
					{Name: "beta.txt", Detail: "TXT · 5 B"},
				},
			},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Row heading", 2*time.Second)
	app.Press("text:Row heading")
	app.Key("space")
	previewTitle := app.WaitFor("text:"+title+" >> nth=0", 2*time.Second)
	meta := app.WaitFor("text:2 items", 2*time.Second)
	if previewTitle.Frame.Size.Height > 24 {
		t.Fatalf("preview title height = %v, want a single 13pt line", previewTitle.Frame.Size.Height)
	}
	if gap := meta.Frame.Origin.Y - previewTitle.Frame.Origin.Y - previewTitle.Frame.Size.Height; gap < 2.5 || gap > 3.5 {
		t.Fatalf("header gap = %v, want 3pt", gap)
	}
	first := app.WaitFor("id:preview-file-row-0", 2*time.Second)
	second := app.WaitFor("id:preview-file-row-1", 2*time.Second)
	if first.Frame.Size.Height < 43.5 {
		t.Fatalf("file row height = %v, want 44pt", first.Frame.Size.Height)
	}
	if gap := second.Frame.Origin.Y - first.Frame.Origin.Y; gap < 53 || gap > 55 {
		t.Fatalf("file row pitch = %v, want 44pt row with 10pt gap", gap)
	}
}
