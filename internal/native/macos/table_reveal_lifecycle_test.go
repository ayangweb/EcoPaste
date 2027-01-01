//go:build darwin

package macos

import (
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryHoverCancellationStopsEveryPendingReveal(t *testing.T) {
	withNoticeMotionPreference(t, false, func() {
		var states []*transition
		// Retire leaked states even when the assertion fails, so the fixture
		// cannot leave callbacks targeting the panel it has just closed.
		defer func() {
			for _, state := range states {
				state.stop()
			}
		}()
		withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
			rows := make([]presentation.HistoryRow, 3)
			for index := range rows {
				rows[index] = presentation.HistoryRow{ID: fmt.Sprint(index), Kind: "text", Title: "match original", Note: "match note"}
			}
			p.SetProp("display", presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3})
			p.SetProp("rows", rows)
			for index := range rows {
				p.updateHover(index)
				state := p.rowReveals[rows[index].ID]
				if state == nil || state.value != 0 || !state.held {
					t.Fatal("fixture did not queue a reveal before its first frame")
				}
				states = append(states, state)
			}
			p.cancelInteractions()
			if len(p.rowReveals) != 0 || p.originalRow != -1 {
				t.Error("cancellation kept a reveal attached to the panel")
			}
			for index, state := range states {
				_, active := transitionFrames[state]
				if active || state.held {
					t.Errorf("cancellation left pending reveal %d registered=%v retained=%v", index, active, state.held)
				}
			}
		})
		// withHistorySelectionPanel closes the native panel before returning.
		for index, state := range states {
			_, active := transitionFrames[state]
			if active || state.held {
				t.Errorf("closed panel left pending reveal %d registered=%v retained=%v", index, active, state.held)
			}
		}
	})
}
