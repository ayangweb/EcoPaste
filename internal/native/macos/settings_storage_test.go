//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsDataDirRow(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		defer i18n.SetLanguage(string(i18n.Current()))

		view, _ := newTestSettingsView(t)
		info := view.dataDirHint
		open := settingsActionButton(t, view, "openDataDirPressed:")
		change := settingsActionButton(t, view, "dataDirPressed:")
		for _, language := range []string{"zh-CN", "en-US", "zh-CN"} {
			i18n.SetLanguage(language)
			view.SetProp("language", language)
			hint := send[CGRect](info.button, sel("frame"))
			center := hint.Origin.Y + hint.Size.Height/2
			right := hint.Origin.X + hint.Size.Width
			for _, button := range []objc.ID{open, change, view.restore} {
				frame := send[CGRect](button, sel("frame"))
				if frame.Origin.X-right < 6 || frame.Origin.Y+frame.Size.Height/2 != center {
					t.Errorf("%s: %q not aligned with preceding control ending at (%v, %v): %+v",
						language, goString(button.Send(sel("title"))), right, center, frame)
				}
				right = frame.Origin.X + frame.Size.Width
			}
			if right != settingsContentX+settingsContentWidth-settingsRowInset {
				t.Errorf("%s: data folder actions end at %v", language, right)
			}
			if got := goString(open.Send(sel("accessibilityLabel"))); got != i18n.T(i18n.SettingsRevealDataDir) {
				t.Errorf("%s: open button label = %q", language, got)
			}
		}
	})
}

func TestSettingsDataDirCancelEmitsNothing(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		original := chooseDataDirectory
		defer func() { chooseDataDirectory = original }()
		chooseDataDirectory = func(completion func(string, bool)) { completion("", false) }
		change := settingsActionButton(t, view, "dataDirPressed:")
		settingsDataDirPressed(0, 0, change)
		if len(*changes) != 0 {
			t.Errorf("cancelled folder selection emitted %+v", *changes)
		}
	})
}

func TestSettingsDataDirHint(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		defer i18n.SetLanguage(string(i18n.Current()))
		i18n.SetLanguage("zh-CN")

		view, _ := newTestSettingsView(t)
		info := view.dataDirHint
		values := presentation.SettingsValues{DataDir: "/tmp/dev"}
		view.SetProp("values", values)
		if send[bool](view.restore, sel("isEnabled")) {
			t.Error("restore is enabled for the default folder")
		}
		short := bounds(info.detail).Size.Height
		values.DataDir = "/Volumes/存储/" + strings.Repeat("Folder", 32) + "/dev"
		values.CanRestoreDataDir = true
		view.SetProp("values", values)
		if !send[bool](view.restore, sel("isEnabled")) || bounds(info.detail).Size.Height <= short {
			t.Error("custom folder did not enable restore and wrap the long path")
		}
		i18n.SetLanguage("en-US")
		view.SetProp("language", "en-US")
		if got := goString(info.detail.Send(sel("stringValue"))); got != values.DataDir {
			t.Errorf("hint path = %q, want %q", got, values.DataDir)
		}
		if got := goString(info.button.Send(sel("accessibilityHelp"))); got != i18n.T(i18n.SettingsDataDirHint)+"\n"+values.DataDir {
			t.Errorf("unexpected accessible folder description %q", got)
		}
		if info.detail.Send(sel("superview")) != info.view || !send[bool](info.detail, sel("isSelectable")) {
			t.Error("path should be selectable inside the help popover")
		}
		view.SetProp("values", presentation.SettingsValues{})
		if !send[bool](info.detail, sel("isHidden")) || goString(info.button.Send(sel("accessibilityHelp"))) != i18n.T(i18n.SettingsDataDirHint) {
			t.Error("help retained an unavailable path")
		}
	})
}

func TestSettingsDataDirHintReopensOnClick(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view, changes := newTestSettingsView(t)
		view.SetProp("values", presentation.SettingsValues{DataDir: "/tmp/dev"})
		view.SetProp("tab", "data")
		info := view.dataDirHint
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: settingsWidth, Height: view.pageHeights["data"]}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))

		info.button.Send(sel("mouseEntered:"), objc.ID(0))
		if !send[bool](info.popover, sel("isShown")) {
			t.Error("hover did not reveal the path")
		}
		info.button.Send(sel("mouseExited:"), objc.ID(0))
		info.button.Send(sel("performClick:"), objc.ID(0))
		info.button.Send(sel("mouseExited:"), objc.ID(0))
		if !info.pinned || !send[bool](info.view.Send(sel("window")), sel("isVisible")) {
			t.Error("clicking immediately after hover did not keep the path visible")
		}
		info.button.Send(sel("performClick:"), objc.ID(0))
		if info.pinned || send[bool](info.popover, sel("isShown")) || len(*changes) != 0 {
			t.Error("second click should dismiss the hint without changing settings")
		}
	})
}

// TestSettingsBackupRowsStandAlone checks that export and import are two
// independent card rows, each carrying its own "?" hint on the row title.
func TestSettingsBackupRowsStandAlone(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		export := send[CGRect](settingsActionButton(t, view, "exportBackupPressed:"), sel("frame"))
		importRow := send[CGRect](settingsActionButton(t, view, "importBackupPressed:"), sel("frame"))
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
