//go:build darwin

package macos

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryHoverBetweenBottomRowsKeepsScrollPosition(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(fmt.Sprintf("reduced=%v", reduced), func(t *testing.T) {
			withNoticeMotionPreference(t, reduced, func() {
				withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
					rows := make([]presentation.HistoryRow, 20)
					for index := range rows {
						rows[index] = presentation.HistoryRow{ID: fmt.Sprint(index), Kind: "text", Title: "match row"}
					}
					outgoing, incoming := len(rows)-2, len(rows)-1
					for _, index := range []int{outgoing, incoming} {
						rows[index].Title = strings.Repeat("match original content ", 30)
						rows[index].Note = "match note"
					}
					p.SetProp("display", presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3})
					p.SetProp("rows", rows)
					p.setOriginalRow(outgoing)
					previous := p.rowReveals[rows[outgoing].ID]
					if previous == nil {
						t.Fatal("outgoing row did not begin revealing its original")
					}
					previous.snap(1)
					clip := p.scroll.Send(sel("contentView"))
					wasUpdating := p.rowRevealLayout
					p.rowRevealLayout = true
					clip.Send(sel("scrollToPoint:"), CGPoint{Y: bounds(p.table).Size.Height - bounds(clip).Size.Height})
					p.scroll.Send(sel("reflectScrolledClipView:"), clip)
					p.rowRevealLayout = wasUpdating
					origin := bounds(clip).Origin
					if origin.Y <= 0 || firstVisibleRow(p.table) >= outgoing {
						t.Fatal("fixture does not show both bottom rows in a scrolled viewport")
					}
					height := historyTableContentHeight(p.rowHeights, rowSpacing)
					p.setOriginalRow(incoming)
					next := p.rowReveals[rows[incoming].ID]
					if next == nil {
						t.Fatal("incoming row did not begin revealing its original")
					}
					if !reduced {
						// The shared driver can repaint the outgoing row first. Advancing
						// both scalars before that callback makes this order deterministic.
						previous.advance()
						next.advance()
						previous.redrawView()
						next.redrawView()
					}
					if got := historyTableContentHeight(p.rowHeights, rowSpacing); math.Abs(got-height) > 0.01 {
						t.Errorf("equal hover endpoints changed document height from %.2f to %.2f", height, got)
					}
					if got := bounds(clip).Origin; math.Abs(got.Y-origin.Y) > 0.01 || got.X != origin.X {
						t.Errorf("switching bottom hover moved the viewport from %+v to %+v", origin, got)
					}
					advanceTransitionFrames()
					if got := historyTableContentHeight(p.rowHeights, rowSpacing); math.Abs(got-height) > 0.01 {
						t.Errorf("shared hover frame changed document height from %.2f to %.2f", height, got)
					}
					if got := bounds(clip).Origin; math.Abs(got.Y-origin.Y) > 0.01 || got.X != origin.X {
						t.Errorf("shared hover frame moved the viewport from %+v to %+v", origin, got)
					}
				})
			})
		})
	}
}
