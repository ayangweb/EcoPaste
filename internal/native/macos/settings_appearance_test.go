//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsTimeFormatSharesDisplayCardAndHelp(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.SetProp("tab", "appearance")
		fields := map[string]*settingsField{}
		for _, field := range view.fields {
			fields[field.path] = field
		}
		density, format := fields["display.density"], fields["display.timeFormat"]
		if density == nil || format == nil {
			t.Fatal("display controls are missing")
		}
		if format.tab != "appearance" || format.kind != "popup" ||
			!send[bool](format.control, sel("isKindOfClass:"), class("NSPopUpButton")) {
			t.Fatal("time format is not a native appearance popup")
		}
		if !slices.Equal(format.options, []string{"relative", "absolute"}) {
			t.Errorf("time format options = %v", format.options)
		}
		document := density.control.Send(sel("superview"))
		subviews := document.Send(sel("subviews"))
		var cards []CGRect
		for index := uint(0); index < send[uint](subviews, sel("count")); index++ {
			child := subviews.Send(sel("objectAtIndex:"), index)
			if send[bool](child, sel("isKindOfClass:"), classNSBox) && send[int64](child, sel("boxType")) == 4 {
				cards = append(cards, send[CGRect](child, sel("frame")))
			}
		}
		if len(cards) != 2 || cards[1].Size.Height != 2*settingsRowHeight {
			t.Fatalf("appearance cards = %+v, want two cards ending with two display rows", cards)
		}
		for row, field := range []*settingsField{density, format} {
			frame := send[CGRect](field.control, sel("frame"))
			want := cards[1].Origin.Y + (float64(row)+0.5)*settingsRowHeight
			if frame.Origin.Y+frame.Size.Height/2 != want || frame.Size.Height != settingsControlHeight {
				t.Errorf("%s frame = %+v, want centered in display row %d", field.path, frame, row)
			}
		}
		var info *settingsInfo
		for _, button := range view.infoButtons {
			if candidate := settingsInfos[button]; candidate.key == i18n.SettingsDensityHint {
				if info != nil {
					t.Fatal("display group has duplicate help buttons")
				}
				info = candidate
			}
		}
		if info == nil {
			t.Fatal("display group has no help button")
		}
		if info.detail != 0 || send[uint](info.view.Send(sel("subviews")), sel("count")) != 1 {
			t.Error("display help has extra detail or status rows")
		}
		if send[bool](info.popover, sel("isShown")) {
			t.Error("display help is visible before hover")
		}
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: settingsWidth, Height: view.pageHeights["appearance"]}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))
		info.popover.Send(sel("setAnimates:"), false)
		info.button.Send(sel("mouseEntered:"), objc.ID(0))
		if !send[bool](info.popover, sel("isShown")) || goString(info.label.Send(sel("stringValue"))) != i18n.T(i18n.SettingsDensityHint) {
			t.Error("hover did not reveal display help")
		}
		info.button.Send(sel("mouseExited:"), objc.ID(0))
		if send[bool](info.popover, sel("isShown")) {
			t.Error("display help remained visible after hover")
		}
	})
}

func TestSettingsTimeFormatChoicesAndLoadedSelection(t *testing.T) {
	onMain(func() {
		defer i18n.SetLanguage(string(i18n.Current()))
		view, changes := newTestSettingsView(t)
		var field *settingsField
		for _, candidate := range view.fields {
			if candidate.path == "display.timeFormat" {
				field = candidate
			}
		}
		if field == nil {
			t.Fatal("time format control is missing")
		}
		for _, language := range []string{"zh-CN", "en-US"} {
			i18n.SetLanguage(language)
			view.applyLanguage(language)
			for index, value := range []string{"relative", "absolute"} {
				view.apply(presentation.SettingsValues{Density: "compact", TimeFormat: value})
				if selected := send[int64](field.control, sel("indexOfSelectedItem")); selected != int64(index) {
					t.Errorf("%s loaded %s at index %d", language, value, selected)
				}
				key := []i18n.Key{i18n.SettingsTimeRelative, i18n.SettingsTimeAbsolute}[index]
				if title := settingsPopupTitle(field.control); title != i18n.T(key) {
					t.Errorf("%s %s title = %q", language, value, title)
				}
				*changes = nil
				settingsPopupChanged(0, 0, field.control)
				if len(*changes) != 1 || (*changes)[0].Path != "display.timeFormat" || (*changes)[0].Value != value {
					t.Errorf("%s %s emitted %+v", language, value, *changes)
				}
			}
		}
	})
}
