//go:build darwin

package macos

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryNoteBothKeepsOriginalAndMeasuredLayout(t *testing.T) {
	image := writeHistoryRowTestImage(t, "note-content.png")
	cases := []struct {
		name       string
		row        presentation.HistoryRow
		contentTag int64
	}{
		{"text", presentation.HistoryRow{Kind: "text", Title: "copied headline", Preview: strings.Repeat("original body ", 12)}, rowTitleTag},
		{"color", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f"}, rowTitleTag},
		{"image", presentation.HistoryRow{Kind: "image", ImagePath: image, ImageWidth: 160, ImageHeight: 90}, rowImageTag},
		{"image file", presentation.HistoryRow{Kind: "files", ImagePath: image, ImageWidth: 160, ImageHeight: 90, Files: []presentation.HistoryFile{{Name: "note-content.png", IsImage: true}}}, rowImageTag},
		{"files", presentation.HistoryRow{Kind: "files", Files: []presentation.HistoryFile{{Name: "draft.txt"}, {Name: "report.pdf"}}}, rowFileLabelBase},
	}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		for _, test := range cases {
			t.Run(test.name, func(t *testing.T) {
				row := test.row
				row.Note, row.Detail = "separate note", "Text · synthetic timestamp"
				display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayBoth, TextMaxLines: 3, ImageMaxHeight: 64}
				height, metrics := historyRowMeasurement(row, display, 420)
				withoutNote := row
				withoutNote.Note = ""
				if base := historyRowHeight(withoutNote, display, 420); height != base+19 {
					t.Errorf("height %.1f, want original %.1f plus one 15pt note and 4pt gap", height, base)
				}
				measured, fresh := newHistoryRow(), newHistoryRow()
				setFrame(measured, 0, 0, 420, height)
				setFrame(fresh, 0, 0, 420, height)
				fillHistoryRow(measured, row, display, false, false, "", metrics)
				fillHistoryRow(fresh, row, display, false, false, "")
				before := noteDisplayFrames(measured)
				for tag, want := range noteDisplayFrames(fresh) {
					if got := before[tag]; got != want {
						t.Errorf("tag %d cached frame %+v, want fresh %+v", tag, got, want)
					}
				}
				content := viewWithTag(measured, test.contentTag)
				if send[bool](content, sel("isHidden")) {
					t.Error("note hides the original content")
				}
				note := viewWithTag(measured, rowNoteTag)
				if send[bool](note, sel("isHidden")) || goString(note.Send(sel("stringValue"))) != i18n.T(i18n.NoteDetailPrefix)+row.Note {
					t.Error("separate note is missing")
				}
				if got := goString(viewWithTag(measured, rowDetailTag).Send(sel("stringValue"))); got != row.Detail {
					t.Errorf("metadata changed to %q", got)
				}
				noteFrame, detailFrame := before[rowNoteTag], before[rowDetailTag]
				contentFrame := before[test.contentTag]
				if noteFrame.Origin.Y < detailFrame.Origin.Y+detailFrame.Size.Height || contentFrame.Origin.Y < noteFrame.Origin.Y+noteFrame.Size.Height {
					t.Error("content, note, and metadata overlap or are out of order")
				}
				if detailFrame.Origin.Y < rowPadY || contentFrame.Origin.Y+contentFrame.Size.Height > height-rowPadY+2 {
					t.Error("measured row clips its rendered content")
				}
				if test.name == "color" && send[bool](rowColorSwatchView(measured), sel("isHidden")) {
					t.Error("note hides the original color swatch")
				}
				fillHistoryRow(measured, row, display, true, false, "", metrics)
				for tag, want := range before {
					if got := noteDisplayFrames(measured)[tag]; got != want {
						t.Errorf("hover changed tag %d frame from %+v to %+v", tag, want, got)
					}
				}
				if got := goString(note.Send(sel("stringValue"))); got != i18n.T(i18n.NoteDetailPrefix)+row.Note {
					t.Error("hover replaced the note")
				}
			})
		}
	})
}

func TestHistoryNoteModesApplyToEveryContentType(t *testing.T) {
	image := writeHistoryRowTestImage(t, "note-modes.png")
	cases := []struct {
		name       string
		row        presentation.HistoryRow
		contentTag int64
	}{
		{"text", presentation.HistoryRow{Kind: "text", Title: "original title", Preview: "original body"}, rowTitleTag},
		{"color", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f"}, rowTitleTag},
		{"image", presentation.HistoryRow{Kind: "image", ImagePath: image, ImageWidth: 160, ImageHeight: 90}, rowImageTag},
		{"image file", presentation.HistoryRow{Kind: "files", ImagePath: image, ImageWidth: 160, ImageHeight: 90, Files: []presentation.HistoryFile{{Name: "note-modes.png", IsImage: true}}}, rowImageTag},
		{"files", presentation.HistoryRow{Kind: "files", Files: []presentation.HistoryFile{{Name: "draft.txt"}, {Name: "report.pdf"}}}, rowFileLabelBase},
	}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		for _, test := range cases {
			t.Run(test.name, func(t *testing.T) {
				cell := newHistoryRow()
				for _, note := range []string{"annotation", " \n\t"} {
					row := test.row
					row.Note, row.Detail = note, "Synthetic metadata"
					hasNote := strings.TrimSpace(note) != ""
					for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
						display := presentation.PanelDisplay{NoteDisplay: mode, TextMaxLines: 3, ImageMaxHeight: 64}
						height, metrics := historyRowMeasurement(row, display, 420)
						setFrame(cell, 0, 0, 420, height)
						for _, reveal := range []bool{false, true, false} {
							fillHistoryRow(cell, row, display, reveal, false, "", metrics)
							wantOriginal := !hasNote || mode == settings.NoteDisplayBoth || mode == settings.NoteDisplayHover && reveal
							layout := rowLayoutFor(cell)
							if wantOriginal {
								if layout.titleText != row.Title || send[bool](viewWithTag(cell, test.contentTag), sel("isHidden")) {
									t.Errorf("mode=%q hover=%v note=%v: original content is missing", mode, reveal, hasNote)
								}
							} else if mode == settings.NoteDisplayHover {
								label := viewWithTag(cell, rowHoverNoteTag)
								if goString(label.Send(sel("stringValue"))) != i18n.T(i18n.NoteDetailPrefix)+strings.TrimSpace(note) || send[bool](label, sel("isHidden")) || !send[bool](viewWithTag(cell, test.contentTag), sel("isHidden")) {
									t.Error("hover note does not replace the visible original body")
								}
							} else if layout.titleText != i18n.T(i18n.NoteDetailPrefix)+strings.TrimSpace(note) || send[bool](viewWithTag(cell, rowTitleTag), sel("isHidden")) || layout.showImage || len(layout.files) != 0 {
								t.Errorf("mode=%q hover=%v: note does not replace the full content body", mode, reveal)
							}
							if hidden := send[bool](rowColorSwatchView(cell), sel("isHidden")); hidden != !(wantOriginal && test.name == "color") {
								t.Errorf("mode=%q hover=%v: color visibility does not follow the original content", mode, reveal)
							}
							noteLabel := viewWithTag(cell, rowNoteTag)
							if hidden := send[bool](noteLabel, sel("isHidden")); hidden != !(hasNote && mode == settings.NoteDisplayBoth) {
								t.Errorf("mode=%q hover=%v note=%v: stale secondary note visibility", mode, reveal, hasNote)
							}
							if layout.detailText != row.Detail {
								t.Errorf("mode=%q hover=%v: metadata changed", mode, reveal)
							}
						}
						if mode == settings.NoteDisplayOnly && hasNote {
							noteRow := presentation.HistoryRow{Kind: "text", Note: note, Detail: row.Detail}
							if want := historyRowHeight(noteRow, display, 420); height != want {
								t.Errorf("note-only height = %.1f, want note body %.1f", height, want)
							}
						}
					}
				}
			})
		}
	})
}

func noteDisplayFrames(cell objc.ID) map[int64]CGRect {
	frames := make(map[int64]CGRect)
	for _, tag := range []int64{rowTitleTag, rowPreviewTag, rowDetailTag, rowNoteTag, rowImageTag, rowFileLabelBase} {
		view := viewWithTag(cell, tag)
		if !send[bool](view, sel("isHidden")) {
			frames[tag] = send[CGRect](view, sel("frame"))
		}
	}
	return frames
}

func TestHistoryNoteBothLongNotesRemainOneSecondaryLine(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayBoth, TextMaxLines: 3}
		row := presentation.HistoryRow{Kind: "text", Title: "original value", Note: "short"}
		wantHeight := historyRowHeight(row, display, 420)
		cell := newHistoryRow()
		for _, note := range []string{"short", "line one\nline two\r\nline three", strings.Repeat("长备注😀 long note ", 200)} {
			row.Note = note
			height, metrics := historyRowMeasurement(row, display, 420)
			if height != wantHeight {
				t.Errorf("note length changes height from %.1f to %.1f", wantHeight, height)
			}
			setFrame(cell, 0, 0, 420, height)
			fillHistoryRow(cell, row, display, false, false, "", metrics)
			label := viewWithTag(cell, rowNoteTag)
			if send[int64](label, sel("maximumNumberOfLines")) != 1 || send[int64](label, sel("lineBreakMode")) != 4 {
				t.Error("note is not a single tail-truncated line")
			}
			if frame := send[CGRect](label, sel("frame")); frame.Size.Height != 15 {
				t.Errorf("note height = %.1f, want 15", frame.Size.Height)
			}
			if size := send[float64](label.Send(sel("font")), sel("pointSize")); size != 12 {
				t.Errorf("note font = %.1f, want 12", size)
			}
			if got := goString(viewWithTag(cell, rowTitleTag).Send(sel("stringValue"))); got != row.Title {
				t.Error("long note replaces the original text")
			}
		}
	})
}

func TestHistoryNoteBothClearsReusedNoteAndKeepsMissingFileFallback(t *testing.T) {
	image := writeHistoryRowTestImage(t, "reused.png")
	missing := filepath.Join(t.TempDir(), "missing.png")
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayBoth, TextMaxLines: 3, ImageMaxHeight: 64}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 140)
		for _, row := range []presentation.HistoryRow{
			{Kind: "text", Title: "plain"},
			{Kind: "image", ImagePath: image, ImageWidth: 8, ImageHeight: 6, Note: " \n\t"},
			{Kind: "files", Files: []presentation.HistoryFile{{Name: "plain.txt"}}},
		} {
			fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "previous", Note: "must be cleared"}, display, false, false, "")
			fillHistoryRow(cell, row, display, false, false, "")
			label := viewWithTag(cell, rowNoteTag)
			if !send[bool](label, sel("isHidden")) || goString(label.Send(sel("stringValue"))) != "" {
				t.Errorf("%s reuse retained the previous note", row.Kind)
			}
			blank := row
			blank.Note = ""
			if historyRowHeight(row, display, 420) != historyRowHeight(blank, display, 420) {
				t.Errorf("%s blank note reserves space", row.Kind)
			}
		}
		row := presentation.HistoryRow{Kind: "files", ImagePath: missing, ImageWidth: 8, ImageHeight: 6, Note: "keep note", Files: []presentation.HistoryFile{{Name: "missing.png", IsImage: true}}}
		fillHistoryRow(cell, row, display, false, false, "")
		layout := rowLayoutFor(cell)
		if layout.showImage || len(layout.files) != 1 || !layout.files[0].Missing {
			t.Error("note mode lost the missing image file fallback")
		}
		if send[bool](viewWithTag(cell, fileRowLabelTag(0)), sel("isHidden")) || send[bool](viewWithTag(cell, rowNoteTag), sel("isHidden")) {
			t.Error("fallback file and note are not both visible")
		}
		if row.Files[0].Missing {
			t.Error("rendering mutated the model file state")
		}
		display.NoteDisplay = settings.NoteDisplayOnly
		fillHistoryRow(cell, row, display, false, false, "")
		if label := viewWithTag(cell, rowNoteTag); !send[bool](label, sel("isHidden")) || goString(label.Send(sel("stringValue"))) != "" {
			t.Error("switching to note only retained the separate note")
		}
	})
}

func TestHistoryNoteDisplayChangesHeightCache(t *testing.T) {
	onMain(func() {
		row := presentation.HistoryRow{Kind: "text", Title: strings.Repeat("original ", 50), Note: "short"}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3}
		before := historyRowHeightKey(row, display, 420)
		panel := &Panel{display: display}
		hoverHeight := panel.measureRowHeights([]presentation.HistoryRow{row})[0]
		display.NoteDisplay = settings.NoteDisplayBoth
		if after := historyRowHeightKey(row, display, 420); after == before {
			t.Error("note display mode is absent from the height cache key")
		}
		panel.display = display
		bothHeight := panel.measureRowHeights([]presentation.HistoryRow{row})[0]
		if bothHeight == hoverHeight || bothHeight != historyRowHeight(row, display, panel.rowWidth()) {
			t.Error("mode change reused a stale row height")
		}
		bothKey := historyRowHeightKey(row, display, 420)
		display.NoteDisplay = settings.NoteDisplayOnly
		if after := historyRowHeightKey(row, display, 420); after == before || after == bothKey {
			t.Error("note-only mode shares another mode's height cache key")
		}
		panel.display = display
		if height := panel.measureRowHeights([]presentation.HistoryRow{row})[0]; height != hoverHeight || height != historyRowHeight(row, display, panel.rowWidth()) {
			t.Error("note-only mode retained the original content's row height")
		}
		display.NoteDisplay = settings.NoteDisplayBoth
		display.TextMaxLines = 1
		panel.display = display
		if dense := panel.measureRowHeights([]presentation.HistoryRow{row})[0]; dense >= bothHeight {
			t.Error("both mode ignored changed text density")
		}
	})
}

func TestHistoryNoteDisplayChangesKeepLiveSearchAndSelection(t *testing.T) {
	withHistorySelectionPanel(t, func(panel *Panel, _ *[]string) {
		panel.rows[0].Note = "first annotation"
		panel.rows[1].Note = "second annotation"
		panel.setRows(panel.rows)
		panelSelectionPressed(0, 0, panel.multiToggle)
		panel.selectMultiple(0, false, false)
		panel.selectMultiple(1, false, false)
		selection, token, query := panel.selection, panel.selectionToken, panel.query
		firstPosition, secondPosition := panel.multi.Position("0"), panel.multi.Position("1")
		if firstPosition == 0 || secondPosition == 0 {
			t.Fatal("fixture did not select both rows")
		}
		display := panel.display
		display.TextMaxLines = 3
		for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly, settings.NoteDisplayBoth} {
			display.NoteDisplay = mode
			panel.SetProp("display", display)
			if panel.query != query || panel.selection != selection || panel.selectionToken != token || !panel.multi.Active() || panel.multi.Position("0") != firstPosition || panel.multi.Position("1") != secondPosition {
				t.Errorf("mode %q changed search or the ordered selection", mode)
			}
			for index := range 2 {
				cell := selectionTestCell(panel, index)
				if cell == 0 {
					t.Fatalf("mode %q has no realized row %d", mode, index)
				}
				note := viewWithTag(cell, rowNoteTag)
				if hidden := send[bool](note, sel("isHidden")); hidden != (mode != settings.NoteDisplayBoth) {
					t.Errorf("mode %q kept stale note visibility in row %d", mode, index)
				}
				if got, want := panel.rowHeights[index], historyRowHeight(panel.rows[index], display, panel.rowWidth()); got != want {
					t.Errorf("mode %q row %d kept stale height %.1f, want %.1f", mode, index, got, want)
				}
			}
		}
	})
}

func TestHistoryNoteBothFollowsSelectionColorsAndSearch(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 120)
		row := presentation.HistoryRow{Kind: "text", Title: "needle original", Note: "needle annotation"}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayBoth, TextMaxLines: 3}
		for _, appearance := range []string{"NSAppearanceNameAqua", "NSAppearanceNameDarkAqua"} {
			cell.Send(sel("setAppearance:"), namedAppearance(appearance))
			for _, selected := range []bool{false, true, false} {
				fillHistoryRow(cell, row, display, false, selected, "needle")
				label := viewWithTag(cell, rowNoteTag)
				label.Send(sel("cell")).Send(sel("setBackgroundStyle:"), int64(1))
				applyHistoryRowText(cell, selected)
				if send[int64](label.Send(sel("cell")), sel("backgroundStyle")) != 0 {
					t.Error("note retained emphasized native background style")
				}
				_, noteColor, _ := historyRowTextColors(selected)
				attr := label.Send(sel("attributedStringValue"))
				text := goString(label.Send(sel("stringValue")))
				length := uint64(len(utf16.Encode([]rune(text))))
				if length == 0 {
					t.Fatal("note text missing")
				}
				color := attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSColor"), length-1, objc.ID(0))
				if !send[bool](color, sel("isEqual:"), noteColor) {
					t.Errorf("%s selected=%v: note has a stale text color", appearance, selected)
				}
				start := uint64(len(utf16.Encode([]rune(text[:strings.Index(text, "needle")]))))
				if attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString("NSBackgroundColor"), start, objc.ID(0)) == 0 || rowTextAttribute(cell, "NSBackgroundColor", 0) == 0 {
					t.Error("original and note do not both retain search highlighting")
				}
				if font := label.Send(sel("font")); math.Abs(send[float64](font, sel("pointSize"))-12) > 0.01 {
					t.Error("selection changed the secondary note font")
				}
			}
		}
	})
}
