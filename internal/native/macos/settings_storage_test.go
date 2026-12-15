//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// TestSettingsBackupRowsStandAlone checks that export and import are two
// independent card rows, each carrying its own "?" hint on the row title.
func TestSettingsBackupRowsStandAlone(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		actionFrame := func(action string) CGRect {
			t.Helper()
			for _, button := range view.buttons {
				if button.Send(sel("action")) == objc.ID(sel(action)) {
					return send[CGRect](button, sel("frame"))
				}
			}
			t.Fatalf("no button for %q", action)
			return CGRect{}
		}

		export := actionFrame("exportBackupPressed:")
		importRow := actionFrame("importBackupPressed:")
		if export.Origin.X != importRow.Origin.X || export.Size.Width != importRow.Size.Width {
			t.Errorf("backup actions are not aligned: export %+v, import %+v", export, importRow)
		}
		if got := importRow.Origin.Y - export.Origin.Y; got != settingsRowHeight {
			t.Errorf("backup rows are %v apart, want one row %v", got, settingsRowHeight)
		}

		hints := map[i18n.Key]CGRect{}
		for _, button := range view.infoButtons {
			if info := settingsInfos[button]; info != nil {
				hints[info.key] = send[CGRect](button, sel("frame"))
			}
		}
		rows := []struct {
			hint i18n.Key
			row  CGRect
		}{
			{hint: i18n.SettingsExportBackupHint, row: export},
			{hint: i18n.SettingsImportBackupHint, row: importRow},
		}
		for _, entry := range rows {
			hint, ok := hints[entry.hint]
			if !ok {
				t.Errorf("backup row %q has no hint button", entry.hint)
				continue
			}
			hintCenter := hint.Origin.Y + hint.Size.Height/2
			rowCenter := entry.row.Origin.Y + entry.row.Size.Height/2
			if hintCenter != rowCenter {
				t.Errorf("hint %q center %v is not on its row center %v", entry.hint, hintCenter, rowCenter)
			}
			if hint.Origin.X >= entry.row.Origin.X {
				t.Errorf("hint %q sits at %v, want it left of the row action", entry.hint, hint.Origin.X)
			}
		}
	})
}
