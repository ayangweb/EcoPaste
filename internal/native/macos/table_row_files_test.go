//go:build darwin

package macos

import (
	"os"
	"testing"
	"unicode/utf16"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryImageFileDisappearsAfterModelRead(t *testing.T) {
	image := writeHistoryRowTestImage(t, "source.png")
	cached := writeHistoryRowTestImage(t, "cached.png")
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		row := presentation.HistoryRow{Kind: "files", ImagePath: image, ImageWidth: 8, ImageHeight: 6,
			Files: []presentation.HistoryFile{{Name: "source.png", IconPath: cached, IsImage: true}}}
		fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		if layout := rowLayoutFor(cell); layout == nil || !layout.showImage {
			t.Error("readable file did not show its image")
			return
		}
		if err := os.Remove(image); err != nil {
			t.Error(err)
			return
		}
		fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		layout := rowLayoutFor(cell)
		if layout == nil || layout.showImage || len(layout.files) != 1 || !layout.files[0].Missing || layout.files[0].IconPath != cached {
			t.Errorf("deleted image fallback = %+v, want missing file with original icon", layout)
			return
		}
		if row.Files[0].Missing {
			t.Error("native fallback mutated the model's file slice")
		}
		if viewWithTag(cell, fileRowIconTag(0)).Send(sel("image")) == 0 {
			t.Error("deleted image file did not retain its cached icon")
		}
		attr := viewWithTag(cell, fileRowLabelTag(0)).Send(sel("attributedStringValue"))
		style := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSStrikethrough"), uint64(0), objc.ID(0))
		if objc.Send[int64](style, sel("integerValue")) != 1 {
			t.Error("deleted image file did not strike its name")
		}
	})
}

func TestHistoryMissingFileNameFollowsSelectionAppearanceAndRecovery(t *testing.T) {
	cached := writeHistoryRowTestImage(t, "cached.png")
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 320, 100)
		files := []presentation.HistoryFile{
			{Name: "报告📎-a-very-long-file-name-that-must-be-truncated.txt", IconPath: cached, Missing: true},
			{Name: "报告📎.txt", IconPath: cached},
		}
		row := presentation.HistoryRow{Kind: "files", Files: files}
		fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "报告")
		for _, appearance := range []string{"NSAppearanceNameAqua", "NSAppearanceNameDarkAqua"} {
			cell.Send(sel("setAppearance:"), namedAppearance(appearance))
			for _, selected := range []bool{false, true, false} {
				setHistoryRowSelected(cell, selected)
				cell.Send(sel("viewDidChangeEffectiveAppearance"))
				for index, entry := range files {
					label := viewWithTag(cell, fileRowLabelTag(index))
					if got := goString(label.Send(sel("stringValue"))); got != entry.Name {
						t.Errorf("%s selected=%t: file name = %q, want %q", appearance, selected, got, entry.Name)
					}
					attr := label.Send(sel("attributedStringValue"))
					length := uint64(len(utf16.Encode([]rune(entry.Name))))
					var wantStyle int64
					if entry.Missing {
						wantStyle = 1
					}
					for offset := range length {
						style := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSStrikethrough"), offset, objc.ID(0))
						if got := objc.Send[int64](style, sel("integerValue")); got != wantStyle {
							t.Errorf("%s selected=%t file %d offset %d: strike = %d", appearance, selected, index, offset, got)
							break
						}
					}
					if attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSBackgroundColor"), uint64(0), objc.ID(0)) == 0 {
						t.Errorf("%s selected=%t file %d lost search highlight", appearance, selected, index)
					}
					color := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSColor"), length-1, objc.ID(0))
					if !objc.Send[bool](color, sel("isEqual:"), historyRowFileLabelColor(selected, entry.Missing)) {
						t.Errorf("%s selected=%t file %d has stale text color", appearance, selected, index)
					}
					if got := goString(label.Send(sel("accessibilityHelp"))); (got == i18n.T(i18n.FileMissing)) != entry.Missing {
						t.Errorf("file %d: accessibility help = %q", index, got)
					}
					if got := objc.Send[int64](label, sel("lineBreakMode")); got != 4 {
						t.Errorf("file %d: line break mode = %d, want tail truncation", index, got)
					}
					paragraph := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSParagraphStyle"), uint64(0), objc.ID(0))
					if paragraph == 0 || objc.Send[int64](paragraph, sel("lineBreakMode")) != 4 {
						t.Errorf("file %d: attributed text does not truncate long names", index)
					}
				}
			}
		}
		fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		label := viewWithTag(cell, fileRowLabelTag(0))
		attr := label.Send(sel("attributedStringValue"))
		var strikeRange NSRange
		style := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSStrikethrough"), uint64(0), &strikeRange)
		if objc.Send[int64](style, sel("integerValue")) != 1 || strikeRange != (NSRange{Length: uint64(len(utf16.Encode([]rune(files[0].Name))))}) {
			t.Errorf("unhighlighted missing file: strike range = %+v", strikeRange)
		}

		// Reusing a struck label for a restored file must clear both the line and AX state.
		files[0].Missing = false
		for _, query := range []string{"报告", ""} {
			fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, true, query)
			label := viewWithTag(cell, fileRowLabelTag(0))
			attr := label.Send(sel("attributedStringValue"))
			style := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSStrikethrough"), uint64(0), objc.ID(0))
			if objc.Send[int64](style, sel("integerValue")) != 0 || goString(label.Send(sel("accessibilityHelp"))) != "" {
				t.Errorf("query=%q: restored file kept missing styling", query)
			}
		}
	})
}
