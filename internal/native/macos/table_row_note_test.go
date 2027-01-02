//go:build darwin

package macos

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryNoteSurfaceFitsContentAcrossWidthsAndScripts(t *testing.T) {
	image := writeHistoryRowTestImage(t, "note-surface.png")
	rows := []presentation.HistoryRow{
		{Kind: "text", Title: "original headline", Preview: "original body", Note: "a short annotation"},
		{Kind: "text", Title: "复制的原始内容", Note: strings.Repeat("中文备注保持清晰并限制高度。", 12)},
		{Kind: "text", Title: "an identifier", Note: strings.Repeat("unbrokenidentifier", 24)},
		{Kind: "text", Title: "meeting agenda", Note: "first line\nsecond line\r\nthird line"},
		{Kind: "text", Title: "mixed scripts", Note: strings.Repeat("👨‍👩‍👧‍👦 café 中文 😀 ", 14)},
		{Kind: "image", ImagePath: image, ImageWidth: 8, ImageHeight: 6, Note: "image annotation"},
		{Kind: "files", Files: []presentation.HistoryFile{{Name: "meeting.md"}, {Name: "missing.pdf", Missing: true}}, Note: "file annotation"},
	}
	withNoteSurfaceCell(t, func(cell objc.ID) {
		for _, width := range []float64{320, 420, 560} {
			for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
				for index, row := range rows {
					name := fmt.Sprintf("%s/width=%.0f/case=%d", mode, width, index)
					display := presentation.PanelDisplay{NoteDisplay: mode, TextMaxLines: 3, ImageMaxHeight: 64}
					height, metrics := historyRowMeasurement(row, display, width)
					setFrame(cell, 0, 0, width, height)
					fillHistoryRow(cell, row, display, false, false, "", metrics)
					labelTag := noteSurfaceLabelTag(mode)
					assertNoteSurfaceGeometry(t, name, cell, labelTag, width, height)
					wantText := strings.TrimSpace(row.Note)
					if mode == settings.NoteDisplayBoth {
						wantText = strings.Join(strings.Fields(row.Note), " ")
					}
					if got := goString(viewWithTag(cell, labelTag).Send(sel("stringValue"))); got != wantText {
						t.Errorf("%s: rendered note = %q, want display text %q", name, got, wantText)
					}
					before := noteSurfaceFrames(cell, labelTag)
					// The real list supplies cached metrics; standalone refills do
					// not. Their native frames must agree at the same row width.
					fillHistoryRow(cell, row, display, false, false, "")
					for key, got := range noteSurfaceFrames(cell, labelTag) {
						if got != before[key] {
							t.Errorf("%s: fresh %s frame %+v differs from cached %+v", name, key, got, before[key])
						}
					}
					if mode == settings.NoteDisplayBoth {
						surface := send[CGRect](rowNoteSurfaceView(cell), sel("frame"))
						for _, tag := range []int64{rowTitleTag, rowPreviewTag, rowImageTag, rowFileLabelBase} {
							view := viewWithTag(cell, tag)
							if send[bool](view, sel("isHidden")) {
								continue
							}
							frame := send[CGRect](view, sel("frame"))
							if frame.Origin.Y < surface.Origin.Y+surface.Size.Height+noteContentGap-0.01 {
								t.Errorf("%s: original body %d overlaps the note surface", name, tag)
							}
						}
					}
				}
			}
		}
	})
}

func TestHistoryNoteSurfaceCapsBothModeAtTwoLines(t *testing.T) {
	row := presentation.HistoryRow{Kind: "text", Title: "original", Note: strings.Repeat("long note 长备注 ", 100)}
	withNoteSurfaceCell(t, func(cell objc.ID) {
		for _, width := range []float64{320, 420, 560} {
			for _, limit := range []int{1, 3, 5} {
				for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
					display := presentation.PanelDisplay{NoteDisplay: mode, TextMaxLines: limit}
					height, metrics := historyRowMeasurement(row, display, width)
					setFrame(cell, 0, 0, width, height)
					fillHistoryRow(cell, row, display, false, false, "", metrics)
					label := viewWithTag(cell, noteSurfaceLabelTag(mode))
					wantLines := limit
					if mode == settings.NoteDisplayBoth {
						wantLines = min(limit, 2)
					}
					if got := send[int64](label, sel("maximumNumberOfLines")); got != int64(wantLines) {
						t.Errorf("%s/%.0f/limit=%d: native line cap = %d, want %d", mode, width, limit, got, wantLines)
					}
					if got := bounds(label).Size.Height; math.Abs(got-float64(wantLines)*15) > 0.01 {
						t.Errorf("%s/%.0f/limit=%d: long note occupies %.1fpt, want %d lines", mode, width, limit, got, wantLines)
					}
					if !send[bool](label.Send(sel("cell")), sel("truncatesLastVisibleLine")) {
						t.Errorf("%s: last visible line does not truncate a long note", mode)
					}
				}
			}
		}
	})
}

func TestHistoryNoteSurfaceHoverSharesClippingAndOpacity(t *testing.T) {
	withNoteSurfaceCell(t, func(cell objc.ID) {
		row := presentation.HistoryRow{Kind: "text", Title: strings.Repeat("original body ", 40), Note: "short note", Detail: "Text · synthetic"}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3}
		_, metrics := historyRowMeasurement(row, display, 420)
		for _, progress := range []float64{0, 0.25, 0.75, 1, 0.5, 0} {
			height := metrics.heightAt(progress)
			setFrame(cell, 0, 0, 420, height)
			fillHistoryRow(cell, row, display, false, false, "", metrics)
			applyHistoryRowReveal(cell, progress)
			layoutHistoryRow(cell, bounds(cell).Size)
			surface, icon, label := rowNoteSurfaceView(cell), viewWithTag(cell, rowNoteIconTag), viewWithTag(cell, rowHoverNoteTag)
			host := viewWithTag(cell, rowTitleTag).Send(sel("superview"))
			if surface.Send(sel("superview")) != host || icon.Send(sel("superview")) != host || label.Send(sel("superview")) != host {
				t.Error("the note background, icon and text do not share the original body's clipped viewport")
			}
			if !send[bool](host.Send(sel("layer")), sel("masksToBounds")) {
				t.Error("hover body does not clip its shrinking children")
			}
			meta := send[CGRect](viewWithTag(cell, rowDetailTag), sel("frame"))
			if bounds(host).Origin.Y < meta.Origin.Y+meta.Size.Height+contentDetailGap-0.01 {
				t.Error("hover viewport extends over the metadata")
			}
			for _, view := range []objc.ID{surface, icon, label} {
				if got := send[float64](view, sel("alphaValue")); math.Abs(got-(1-progress)) > 0.001 {
					t.Errorf("progress %.2f: note child opacity %.3f disagrees with its body", progress, got)
				}
				if hidden := send[bool](view, sel("isHidden")); hidden != (progress == 1) {
					t.Errorf("progress %.2f: note child hidden=%v", progress, hidden)
				}
			}
		}
	})
}

func TestHistoryNoteSurfaceRetainsFullAccessibleTextAndTooltip(t *testing.T) {
	withNoteSurfaceCell(t, func(cell objc.ID) {
		previous := i18n.Current()
		defer i18n.SetLanguage(string(previous))
		full := " First annotation line 👨‍👩‍👧‍👦\n第二行 contains extra   spacing \n"
		row := presentation.HistoryRow{Kind: "text", Title: "original", Note: full}
		setFrame(cell, 0, 0, 320, 150)
		for _, language := range []string{"en-US", "zh-CN"} {
			i18n.SetLanguage(language)
			for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayOnly, settings.NoteDisplayHover} {
				fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: mode, TextMaxLines: 1}, false, false, "")
				label := viewWithTag(cell, noteSurfaceLabelTag(mode))
				for _, decoration := range []objc.ID{rowNoteSurfaceView(cell), viewWithTag(cell, rowNoteIconTag)} {
					// The note label owns the full description. Decorations stay
					// hidden from accessibility and must not add another tooltip.
					if !send[bool](decoration, sel("isAccessibilityHidden")) || goString(decoration.Send(sel("toolTip"))) != "" {
						t.Errorf("%s/%s: note decoration duplicates the accessible note", language, mode)
					}
				}
				wantAX := i18n.T(i18n.NoteDetailPrefix) + strings.TrimSpace(full)
				if got := goString(label.Send(sel("accessibilityLabel"))); got != wantAX {
					t.Errorf("%s/%s: accessible note = %q, want the full labeled note", language, mode, got)
				}
				// The tooltip and accessible label describe the same full note.
				wantTip := wantAX
				if mode == settings.NoteDisplayHover {
					wantTip = ""
					for _, tag := range []int64{rowTitleTag, rowNoteTag, rowHoverNoteTag} {
						if goString(viewWithTag(cell, tag).Send(sel("toolTip"))) != "" {
							t.Error("hover reveal competes with a stale note tooltip")
						}
					}
				}
				if got := goString(label.Send(sel("toolTip"))); got != wantTip {
					t.Errorf("%s/%s: tooltip = %q, want full text or no tooltip in hover mode", language, mode, got)
				}
			}
		}
	})
}

func TestHistoryNoteSurfaceClearsReusedChromeAndColorMarker(t *testing.T) {
	withNoteSurfaceCell(t, func(cell objc.ID) {
		setFrame(cell, 0, 0, 420, 160)
		color := presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#4F7AFF", Note: "#4F7AFF"}
		for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayOnly, settings.NoteDisplayHover} {
			display := presentation.PanelDisplay{NoteDisplay: mode, TextMaxLines: 3}
			fillHistoryRow(cell, color, display, false, false, "")
			if got := send[bool](rowColorSwatchView(cell), sel("isHidden")); got != (mode != settings.NoteDisplayBoth) {
				t.Errorf("%s: a note equal to its original color leaks the color marker", mode)
			}
			for _, note := range []string{"", " \n\t"} {
				fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "reused original", Note: note}, display, false, false, "")
				for _, view := range []objc.ID{rowNoteSurfaceView(cell), viewWithTag(cell, rowNoteIconTag)} {
					if !send[bool](view, sel("isHidden")) || goString(view.Send(sel("toolTip"))) != "" {
						t.Errorf("%s: a reused blank note keeps visible chrome or a stale tooltip", mode)
					}
				}
				for _, tag := range []int64{rowTitleTag, rowNoteTag, rowHoverNoteTag} {
					label := viewWithTag(cell, tag)
					if goString(label.Send(sel("toolTip"))) != "" || goString(label.Send(sel("accessibilityLabel"))) != "" {
						t.Errorf("%s: reused label %d retains note semantics", mode, tag)
					}
					if tag != rowTitleTag && (!send[bool](label, sel("isHidden")) || goString(label.Send(sel("stringValue"))) != "") {
						t.Errorf("%s: reused label %d retains note text", mode, tag)
					}
				}
			}
		}
	})
}

func TestHistoryNoteSurfaceColorsFollowThemeAndSelection(t *testing.T) {
	withNoteSurfaceCell(t, func(cell objc.ID) {
		setFrame(cell, 0, 0, 420, 120)
		row := presentation.HistoryRow{Kind: "text", Title: "original", Note: "annotation"}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayBoth, TextMaxLines: 3}
		for _, appearance := range []string{"NSAppearanceNameAqua", "NSAppearanceNameDarkAqua", "NSAppearanceNameAqua"} {
			cell.Send(sel("setAppearance:"), namedAppearance(appearance))
			for _, selected := range []bool{false, true, false} {
				fillHistoryRow(cell, row, display, false, selected, "")
				cell.Send(sel("viewDidChangeEffectiveAppearance"))
				fill := rowNoteSurfaceView(cell).Send(sel("fillColor"))
				wantAlpha := 0.045
				if appearance == "NSAppearanceNameDarkAqua" {
					wantAlpha = 0.08
				}
				wantInk := objc.ID(classNSColor).Send(sel("labelColor"))
				wantIcon := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
				if selected {
					wantAlpha = 0.12
					wantInk = objc.ID(classNSColor).Send(sel("alternateSelectedControlTextColor"))
					wantIcon = wantInk.Send(sel("colorWithAlphaComponent:"), 0.85)
				}
				assertNoteSurfaceColor(t, appearance, fill, wantInk.Send(sel("colorWithAlphaComponent:"), wantAlpha))
				icon := viewWithTag(cell, rowNoteIconTag)
				assertNoteSurfaceColor(t, appearance, icon.Send(sel("contentTintColor")), wantIcon)
				if image := icon.Send(sel("image")); image == 0 || !send[bool](image, sel("isTemplate")) {
					t.Error("note icon is missing or cannot follow native tint colors")
				}
			}
		}
	})
}

func withNoteSurfaceCell(t *testing.T, run func(objc.ID)) {
	t.Helper()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		run(newHistoryRow())
	})
}

func noteSurfaceLabelTag(mode settings.NoteDisplay) int64 {
	switch mode {
	case settings.NoteDisplayBoth:
		return rowNoteTag
	case settings.NoteDisplayHover:
		return rowHoverNoteTag
	default:
		return rowTitleTag
	}
}

func noteSurfaceFrames(cell objc.ID, labelTag int64) map[string]CGRect {
	return map[string]CGRect{
		"surface": send[CGRect](rowNoteSurfaceView(cell), sel("frame")),
		"icon":    send[CGRect](viewWithTag(cell, rowNoteIconTag), sel("frame")),
		"label":   send[CGRect](viewWithTag(cell, labelTag), sel("frame")),
		"detail":  send[CGRect](viewWithTag(cell, rowDetailTag), sel("frame")),
	}
}

func assertNoteSurfaceGeometry(t *testing.T, name string, cell objc.ID, labelTag int64, width, height float64) {
	t.Helper()
	frames := noteSurfaceFrames(cell, labelTag)
	surface, icon, label, detail := frames["surface"], frames["icon"], frames["label"], frames["detail"]
	if surface.Origin.X != rowContentLeft() || surface.Size.Width != rowContentWidth(width) {
		t.Errorf("%s: note is not aligned to the original content column: %+v", name, surface)
	}
	if label.Origin.X < icon.Origin.X+icon.Size.Width+rowNoteIconGap-0.01 ||
		label.Origin.X+label.Size.Width > surface.Origin.X+surface.Size.Width-rowNotePaddingX+0.01 ||
		label.Origin.Y < surface.Origin.Y+rowNotePaddingY-0.01 ||
		label.Origin.Y+label.Size.Height > surface.Origin.Y+surface.Size.Height-rowNotePaddingY+0.01 {
		t.Errorf("%s: note text overlaps the icon or escapes the surface: %+v", name, frames)
	}
	if icon.Origin.X < surface.Origin.X+rowNotePaddingX-0.01 || icon.Size.Width != 13 || icon.Size.Height != 13 ||
		icon.Origin.Y < surface.Origin.Y || icon.Origin.Y+icon.Size.Height > surface.Origin.Y+surface.Size.Height {
		t.Errorf("%s: note icon escapes the surface: %+v", name, frames)
	}
	if surface.Origin.Y < detail.Origin.Y+detail.Size.Height+contentDetailGap-0.01 ||
		surface.Origin.Y+surface.Size.Height > height-rowPadY+0.01 {
		t.Errorf("%s: note overlaps metadata or clips outside its measured row: %+v", name, frames)
	}
	for _, view := range []objc.ID{rowNoteSurfaceView(cell), viewWithTag(cell, rowNoteIconTag), viewWithTag(cell, labelTag)} {
		if send[bool](view, sel("isHidden")) {
			t.Errorf("%s: expected note surface, icon and text to be visible", name)
		}
	}
}

func assertNoteSurfaceColor(t *testing.T, appearance string, got, want objc.ID) {
	t.Helper()
	red, green, blue, alpha := resolvedSettingsRGBA(got, appearance)
	wantRed, wantGreen, wantBlue, wantAlpha := resolvedSettingsRGBA(want, appearance)
	if math.Abs(red-wantRed) > 0.002 || math.Abs(green-wantGreen) > 0.002 ||
		math.Abs(blue-wantBlue) > 0.002 || math.Abs(alpha-wantAlpha) > 0.002 {
		t.Errorf("%s: note color (%f,%f,%f,%f), want (%f,%f,%f,%f)", appearance,
			red, green, blue, alpha, wantRed, wantGreen, wantBlue, wantAlpha)
	}
}
