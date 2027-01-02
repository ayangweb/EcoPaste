//go:build darwin

package macos

import (
	"math"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryHoverCoordinatesContentAndHeight(t *testing.T) {
	for _, shrinking := range []bool{false, true} {
		withNoticeMotionPreference(t, false, func() {
			withHistorySelectionPanel(t, func(p *Panel, selections *[]string) {
				row := presentation.HistoryRow{ID: "hover", Kind: "text", Title: strings.Repeat("match original ", 40), Note: "match note", Detail: "Text · synthetic"}
				if shrinking {
					row.Title, row.Note = row.Note, row.Title
				}
				p.SetProp("display", presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 96})
				p.SetProp("rows", []presentation.HistoryRow{row, {ID: "next", Kind: "text", Title: "following row"}})
				cell := selectionTestCell(p, 0)
				width := bounds(cell).Size.Width
				metrics := p.rowMetrics[0]
				normalHeight := p.rowHeights[0]
				nextY := send[CGRect](p.table, sel("rectOfRow:"), int64(1)).Origin.Y
				if normalHeight == metrics.revealedHeight {
					t.Fatal("fixture has equal note and original heights")
				}
				p.updateHover(0)
				state := p.rowReveals[row.ID]
				if state == nil || state.value != 0 || p.rowHeights[0] != normalHeight {
					t.Fatal("hover jumped straight to the original content")
				}
				advanceTransitionFrames()
				if state.value <= 0 || state.value >= 1 {
					t.Fatal("no intermediate hover frame")
				}
				assertHoverFrame(t, p, cell, metrics, state.value, width)
				if delta := send[CGRect](p.table, sel("rectOfRow:"), int64(1)).Origin.Y - nextY; math.Abs(delta-(p.rowHeights[0]-normalHeight)) > 0.01 {
					t.Errorf("following row moved %.2f, want %.2f", delta, p.rowHeights[0]-normalHeight)
				}
				before := state.value
				p.setOriginalRow(-1)
				if state.value != before {
					t.Error("reversing hover reset the current opacity")
				}
				advanceTransitionFrames()
				if state.value >= before {
					t.Error("reversed hover did not start moving back")
				}
				assertHoverFrame(t, p, cell, metrics, state.value, width)
				p.setOriginalRow(0)
				for range 40 {
					advanceTransitionFrames()
				}
				assertHoverFrame(t, p, cell, metrics, 1, width)
				if selectionTestCell(p, 0) != cell || p.selection != row.ID {
					t.Error("hover rebuilt the cell or changed selection")
				}
				p.hideHover()
				for range 40 {
					advanceTransitionFrames()
				}
				assertHoverFrame(t, p, cell, metrics, 0, width)
				if len(p.rowReveals) != 0 || state.held {
					t.Error("settled hover retained an animation owner")
				}
			})
		})
	}
}

func assertHoverFrame(t *testing.T, p *Panel, cell objc.ID, metrics rowMeasurement, progress, width float64) {
	t.Helper()
	if got := p.rowHeights[0]; math.Abs(got-metrics.heightAt(progress)) > 0.01 {
		t.Errorf("height %.2f does not follow content progress %.3f", got, progress)
	}
	if bounds(cell).Size.Width != width || p.rowWidth() != width {
		t.Errorf("hover changed width from %.2f to cell/viewport %.2f/%.2f", width, bounds(cell).Size.Width, p.rowWidth())
	}
	for _, body := range []struct {
		tag   int64
		alpha float64
	}{{rowTitleTag, progress}, {rowHoverNoteTag, 1 - progress}, {rowNoteIconTag, 1 - progress}} {
		view := viewWithTag(cell, body.tag)
		if got := send[float64](view, sel("alphaValue")); math.Abs(got-body.alpha) > 0.001 {
			t.Errorf("body %d opacity %.3f, want %.3f", body.tag, got, body.alpha)
		}
		if hidden := send[bool](view, sel("isHidden")); hidden != (body.alpha == 0) {
			t.Errorf("body %d visibility disagrees with opacity", body.tag)
		}
	}
	title := viewWithTag(cell, rowTitleTag)
	note := rowNoteSurfaceView(cell)
	if got := send[float64](note, sel("alphaValue")); math.Abs(got-(1-progress)) > 0.001 {
		t.Error("note surface does not fade with its text and icon")
	}
	titleFrame, noteFrame := send[CGRect](title, sel("frame")), send[CGRect](note, sel("frame"))
	if math.Abs(titleFrame.Origin.Y+titleFrame.Size.Height-noteFrame.Origin.Y-noteFrame.Size.Height) > 0.01 {
		t.Error("the note surface and original do not share a top edge")
	}
	host := title.Send(sel("superview"))
	detail := send[CGRect](viewWithTag(cell, rowDetailTag), sel("frame"))
	if bounds(host).Origin.Y < detail.Origin.Y+detail.Size.Height+contentDetailGap-0.01 || !send[bool](host.Send(sel("layer")), sel("masksToBounds")) {
		t.Error("the shrinking content is not clipped above the metadata")
	}
}

func TestHistoryHoverSurvivesReloadAppendAndResize(t *testing.T) {
	withNoticeMotionPreference(t, false, func() {
		withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
			rows := []presentation.HistoryRow{{ID: "hover", Kind: "text", Title: strings.Repeat("match original ", 30), Note: "match note"}, {ID: "next", Title: "next"}}
			p.SetProp("display", presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3})
			p.SetProp("rows", rows)
			p.updateHover(0)
			advanceTransitionFrames()
			state := p.rowReveals["hover"]
			progress := state.value
			rows = append(rows, presentation.HistoryRow{ID: "tail", Title: "appended"})
			p.SetProp("rows", rows)
			if p.rowRevealProgress("hover") != progress || p.rowHeights[0] != p.rowMetrics[0].heightAt(progress) {
				t.Error("pagination reset the active reveal")
			}
			rows = append([]presentation.HistoryRow(nil), rows...)
			rows[0], rows[1] = rows[1], rows[0]
			p.SetProp("rows", rows)
			if p.originalRow != 1 || p.rowReveals["hover"] != state {
				t.Error("reordering lost the reveal's stable identity")
			}
			setFrame(p.view, 0, 0, 320, 560)
			layoutPanel(p, 320, 560)
			if p.rowHeights[1] != p.rowMetrics[1].heightAt(progress) || p.rowMetrics[1].width != rowContentWidth(p.rowWidth()) {
				t.Error("resize did not remeasure both endpoints at the current progress")
			}
			p.SetProp("rows", rows[:1])
			if p.rowReveals["hover"] != nil || state.held {
				t.Error("removed row kept a running animation")
			}
		})
	})
}

func TestHistoryHoverReducedMotionAndModeChange(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		withNoticeMotionPreference(t, reduced, func() {
			withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
				p.SetProp("rows", []presentation.HistoryRow{{ID: "hover", Title: strings.Repeat("match original ", 30), Note: "match note"}})
				p.updateHover(0)
				state := p.rowReveals["hover"]
				if reduced && (state.value != 1 || state.held || p.rowHeights[0] != p.rowMetrics[0].revealedHeight) {
					t.Error("reduced motion did not apply both endpoints immediately")
				}
				display := p.display
				display.NoteDisplay = settings.NoteDisplayOnly
				p.SetProp("display", display)
				advanceTransitionFrames()
				if len(p.rowReveals) != 0 || state.held || p.originalRow != -1 || p.rowHeights[0] != p.rowMetrics[0].height {
					t.Error("changing note mode left a stale animation or height")
				}
			})
		})
	}
}

func TestHistoryHoverKeepsLegacyScrollerGutter(t *testing.T) {
	withNoticeMotionPreference(t, true, func() {
		withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
			p.scroll.Send(sel("setScrollerStyle:"), int64(0))
			p.SetProp("display", presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 600})
			row := presentation.HistoryRow{ID: "hover", Kind: "files", Note: "match note", Files: make([]presentation.HistoryFile, 5)}
			p.SetProp("rows", []presentation.HistoryRow{row})
			setFrame(p.scroll, 0, 0, 400, 80)
			p.syncTableFrame()
			width := p.rowWidth()
			if p.rowHeights[0] >= 80 || p.rowMetrics[0].revealedHeight <= 80 {
				t.Fatal("fixture does not cross the scrollable threshold")
			}
			for _, index := range []int{0, -1, 0, -1} {
				p.setOriginalRow(index)
				if p.rowWidth() != width {
					t.Errorf("legacy scroller changed width from %.2f to %.2f", width, p.rowWidth())
				}
			}
		})
	})
}
