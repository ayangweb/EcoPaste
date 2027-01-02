//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryRowReplacementRemeasuresNote(t *testing.T) {
	longNote := strings.Repeat("long note 备注 😀 ", 100)
	for _, mode := range []settings.NoteDisplay{settings.NoteDisplayHover, settings.NoteDisplayOnly} {
		for _, test := range []struct {
			name    string
			before  string
			after   string
			shorter bool
		}{
			{"grow", "short", longNote, false},
			{"shrink", longNote, "short", false},
			{"shorter list grows note", "short", longNote, true},
			{"shorter list shrinks note", longNote, "short", true},
		} {
			t.Run(fmt.Sprintf("%s/mode=%s", test.name, mode), func(t *testing.T) {
				onMain(func() {
					pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
					defer pool.Send(sel("drain"))
					panel := NewPanel(nil).(*Panel)
					defer panel.Close()
					panel.cx = selectionTestEmitter(func(string, any) {})
					display := presentation.PanelDisplay{NoteDisplay: mode, TextMaxLines: 3, ImageMaxHeight: 32, FileMaxCount: 3}
					panel.SetProp("display", display)
					previous := []presentation.HistoryRow{{ID: "same", Kind: "text", Title: "headline", Note: test.before}}
					if test.shorter {
						previous = append(previous, presentation.HistoryRow{ID: "removed", Kind: "text", Title: "other"})
					}
					panel.SetProp("rows", previous)
					before := panel.rowHeights[0]
					next := []presentation.HistoryRow{{ID: "same", Kind: "text", Title: "headline", Note: test.after}}
					want := historyRowHeight(next[0], display, panel.rowWidth())
					if before == want {
						t.Error("fixture did not change the row's natural height")
						return
					}
					// NSGo omits unchanged props, so this update must not rely on
					// receiving display again to invalidate the height cache.
					panel.SetProp("rows", next)
					if got := panel.rowHeights[0]; got != want {
						t.Errorf("cached height = %.0f, want %.0f after replacing note", got, want)
					}
					spacing := objc.Send[CGSize](panel.table, sel("intercellSpacing")).Height
					if got := objc.Send[CGRect](panel.table, sel("rectOfRow:"), int64(0)).Size.Height; got != want+spacing {
						t.Errorf("NSTableView row height = %.0f, want %.0f including spacing", got, want+spacing)
					}
					if panel.selection != "same" {
						t.Errorf("selection = %q, want retained row", panel.selection)
					}
				})
			})
		}
	}
}
