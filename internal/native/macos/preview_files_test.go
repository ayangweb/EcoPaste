//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func fileListPreviewContent(files ...presentation.HistoryFile) presentation.PreviewContent {
	return presentation.PreviewContent{
		Active:   true,
		Kind:     "files",
		Title:    "File Preview",
		FileList: &presentation.FilePreviewList{Files: files},
	}
}

func TestFilePreviewShowsFileIconAndName(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()

		iconPath := writeHistoryRowTestImage(t, "preview-file.png")
		path := "/Users/demo/Documents/report.pdf"
		panel.setPreview(fileListPreviewContent(presentation.HistoryFile{
			Name: "report.pdf", Path: path, Detail: "PDF · 2.4 MB", IconPath: iconPath,
		}))

		if len(panel.previewFileRows) != 1 {
			t.Fatalf("file rows = %d, want 1", len(panel.previewFileRows))
		}
		row := panel.previewFileRows[0]
		if got := goString(row.name.Send(sel("stringValue"))); got != "report.pdf" {
			t.Errorf("file name = %q", got)
		}
		if got := goString(row.detail.Send(sel("stringValue"))); got != "PDF · 2.4 MB" {
			t.Errorf("file detail = %q", got)
		}
		if got := goString(row.name.Send(sel("toolTip"))); got != path {
			t.Errorf("name tooltip = %q, want the full path", got)
		}
		if got := goString(row.view.Send(sel("accessibilityHelp"))); got != path {
			t.Errorf("row accessibility help = %q, want the full path", got)
		}
		if got := goString(row.view.Send(sel("accessibilityRole"))); got != "AXGroup" {
			t.Errorf("row accessibility role = %q, want AXGroup", got)
		}
		if got := goString(row.view.Send(sel("accessibilityLabel"))); got != "report.pdf" {
			t.Errorf("row accessibility label = %q", got)
		}
		if got := send[int64](row.name, sel("lineBreakMode")); got != 5 {
			t.Errorf("file name line break mode = %d, want middle truncation", got)
		}
		if got := send[int64](row.name, sel("maximumNumberOfLines")); got != 1 {
			t.Errorf("file name maximum lines = %d, want 1", got)
		}
		if got := bounds(row.icon).Size; got != (CGSize{Width: previewFileIconSize, Height: previewFileIconSize}) {
			t.Errorf("file icon size = %+v, want %v", got, previewFileIconSize)
		}
		if row.icon.Send(sel("image")) == 0 {
			t.Error("file icon did not load its cached Finder image")
		}
		if got := send[int64](row.icon, sel("imageScaling")); got != 3 {
			t.Errorf("file icon scaling = %d, want proportional scaling up or down", got)
		}
		if got := panel.previewScroll.Send(sel("documentView")); got != panel.previewFileList {
			t.Error("file preview did not install the file list as the scroll document view")
		}
	})
}

func TestFilePreviewFallsBackToKindIcon(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()

		panel.setPreview(fileListPreviewContent(presentation.HistoryFile{
			Name: "gone.txt", Path: "/tmp/gone.txt", Detail: "已丢失", Missing: true,
		}))
		if len(panel.previewFileRows) != 1 {
			t.Fatalf("file rows = %d, want 1", len(panel.previewFileRows))
		}
		row := panel.previewFileRows[0]
		icon, ok := fileKindIcons[row.icon]
		if !ok {
			t.Fatal("missing file icon did not use a Kubai fallback")
		}
		if icon.size != previewFileIconSize {
			t.Errorf("fallback icon size = %v, want %v", icon.size, previewFileIconSize)
		}
		if got := goString(row.detail.Send(sel("stringValue"))); got != "已丢失" {
			t.Errorf("missing file detail = %q", got)
		}
	})
}

func TestFilePreviewSizeFollowsFileList(t *testing.T) {
	one := fileListPreviewContent(presentation.HistoryFile{Name: "a.txt"})
	_, oneHeight := previewSizeWithAttributedText(one, 0, previewMaxHeight, 0)
	if want := previewChrome(one.Meta) + previewFileListHeight(1, false); oneHeight != max(want, previewMinHeight) {
		t.Errorf("one-file preview height = %v, want %v", oneHeight, max(want, previewMinHeight))
	}

	two := fileListPreviewContent(presentation.HistoryFile{Name: "a.txt"}, presentation.HistoryFile{Name: "b.txt"})
	_, twoHeight := previewSizeWithAttributedText(two, 0, previewMaxHeight, 0)
	if twoHeight <= oneHeight {
		t.Errorf("two-file preview height %v is not taller than one-file height %v", twoHeight, oneHeight)
	}

	many := fileListPreviewContent(make([]presentation.HistoryFile, 64)...)
	_, manyHeight := previewSizeWithAttributedText(many, 0, previewMaxHeight, 0)
	if manyHeight != previewMaxHeight {
		t.Errorf("64-file preview height = %v, want the %v cap", manyHeight, previewMaxHeight)
	}

	noted := fileListPreviewContent(presentation.HistoryFile{Name: "a.txt"})
	noted.FileList.Note = "only the first 1 of 2 items"
	_, notedHeight := previewSizeWithAttributedText(noted, 0, previewMaxHeight, 0)
	if want := previewChrome(noted.Meta) + previewFileListHeight(1, true); notedHeight != want {
		t.Errorf("noted preview height = %v, want %v", notedHeight, want)
	}
}

func TestFilePreviewSwitchesDocumentViewAndClearsRows(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()

		panel.setPreview(fileListPreviewContent(presentation.HistoryFile{Name: "a.txt", Detail: "TXT · 1 B"}))
		if len(panel.previewFileRows) != 1 || panel.previewScroll.Send(sel("documentView")) != panel.previewFileList {
			t.Fatal("file preview was not installed")
		}
		if count := objc.Send[uint](panel.previewText, sel("retainCount")); count < 1 {
			t.Fatal("file preview switch released the reusable text view")
		}
		panel.setPreview(presentation.PreviewContent{Active: true, Text: "plain text"})
		if len(panel.previewFileRows) != 0 {
			t.Error("switching to a text preview kept the file rows")
		}
		if got := panel.previewScroll.Send(sel("documentView")); got != panel.previewText {
			t.Error("switching to a text preview did not restore the text document view")
		}
		if got := goString(panel.previewText.Send(sel("string"))); got != "plain text" {
			t.Errorf("text preview = %q", got)
		}
		panel.setPreview(presentation.PreviewContent{})
		if len(panel.previewFileRows) != 0 || panel.previewScroll.Send(sel("documentView")) != panel.previewText {
			t.Error("closing the preview kept the file list")
		}
	})
}

func TestFilePreviewFileNoteShowsTruncatedMessage(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()

		content := fileListPreviewContent(presentation.HistoryFile{Name: "a.txt"})
		content.FileList.Note = "Showing the first 1 of 2 items."
		panel.setPreview(content)
		if got := goString(panel.previewFileNote.Send(sel("stringValue"))); got != content.FileList.Note {
			t.Errorf("file note = %q", got)
		}
		if objc.Send[bool](panel.previewFileNote, sel("isHidden")) {
			t.Error("file note stayed hidden")
		}
		panel.setPreview(fileListPreviewContent(presentation.HistoryFile{Name: "a.txt"}))
		if !objc.Send[bool](panel.previewFileNote, sel("isHidden")) || strings.TrimSpace(goString(panel.previewFileNote.Send(sel("stringValue")))) != "" {
			t.Error("file note remained after a preview without a note")
		}
	})
}
