//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsMouseActionsShareCardAndHaveRowHints(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.SetProp("tab", "interaction")

		fields := map[string]*settingsField{}
		for _, field := range view.fields {
			if field.tab == "interaction" {
				fields[field.path] = field
			}
		}
		left, middle, open := fields["content.autoPaste"], fields["content.middleClickAction"], fields["window.middleClick"]
		if left == nil || middle == nil || open == nil {
			t.Fatal("mouse action controls are missing")
		}
		for _, field := range []*settingsField{left, middle} {
			if field.kind != "popup" || !send[bool](field.control, sel("isKindOfClass:"), class("NSPopUpButton")) {
				t.Errorf("%s is not a native popup", field.path)
			}
		}
		if open.kind != "bool" || !send[bool](open.control, sel("isKindOfClass:"), class("NSSwitch")) {
			t.Error("global middle-click open is not an independent native switch")
		}
		if !slices.Equal(middle.options, []string{"disabled", "copy", "paste", "pastePlain"}) {
			t.Errorf("middle-click action options = %v", middle.options)
		}
		if len(middle.choices) != 4 {
			t.Fatalf("middle-click action labels = %+v", middle.choices)
		}
		for index, key := range []i18n.Key{i18n.SettingsDisabled, i18n.MenuCopy, i18n.MenuPaste, i18n.SettingsMiddleClickPastePlain} {
			if middle.choices[index].Key != key {
				t.Errorf("middle-click action label %d = %v, want %v", index, middle.choices[index].Key, key)
			}
		}
		document := left.control.Send(sel("superview"))
		subviews := document.Send(sel("subviews"))
		var cards []CGRect
		for index := uint(0); index < send[uint](subviews, sel("count")); index++ {
			child := subviews.Send(sel("objectAtIndex:"), index)
			if send[bool](child, sel("isKindOfClass:"), classNSBox) && send[int64](child, sel("boxType")) == 4 {
				cards = append(cards, send[CGRect](child, sel("frame")))
			}
		}
		groups := [][]string{
			{"window.position", "window.defaultPinned", "window.clearFiltersOnOpen", "window.scrollToTopOnOpen"},
			{"content.autoPaste", "content.middleClickAction", "window.middleClick"},
			{"content.copyThenHideWindow", "content.updateOnReuse", "content.autoFavorite", "content.noteDisplay"},
			{"sounds.copy.effect", "sounds.paste.effect"},
		}
		if len(cards) != len(groups) {
			t.Fatalf("interaction has %d cards, want %d", len(cards), len(groups))
		}
		for index, paths := range groups {
			card := cards[index]
			if card.Size.Height != float64(len(paths))*settingsRowHeight {
				t.Errorf("card %d height = %v, want %d rows", index, card.Size.Height, len(paths))
			}
			for row, path := range paths {
				field := fields[path]
				if field == nil {
					t.Fatalf("interaction control %q is missing", path)
				}
				frame := send[CGRect](field.control, sel("frame"))
				want := card.Origin.Y + (float64(row)+0.5)*settingsRowHeight
				if center := frame.Origin.Y + frame.Size.Height/2; center != want {
					t.Errorf("%s center = %v, want %v in card %d row %d", path, center, want, index, row)
				}
			}
		}

		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: settingsWidth, Height: view.pageHeights["interaction"]}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))

		for _, row := range []struct {
			field *settingsField
			hint  i18n.Key
		}{
			{fields["window.defaultPinned"], i18n.SettingsDefaultPinnedHint},
			{left, i18n.SettingsInteractionIntro},
			{middle, i18n.SettingsMiddleClickActionHint},
			{open, i18n.SettingsMiddleClickOpenHint},
		} {
			var info *settingsInfo
			for _, button := range view.infoButtons {
				if candidate := settingsInfos[button]; candidate.key == row.hint {
					if info != nil {
						t.Fatalf("%s has duplicate help buttons", row.field.path)
					}
					info = candidate
				}
			}
			if info == nil {
				t.Fatalf("%s has no help button", row.field.path)
			}
			control := send[CGRect](row.field.control, sel("frame"))
			hint := send[CGRect](info.button, sel("frame"))
			if hint.Origin.Y+hint.Size.Height/2 != control.Origin.Y+control.Size.Height/2 ||
				hint.Origin.X+hint.Size.Width >= control.Origin.X {
				t.Errorf("%s help is not aligned beside its row title", row.field.path)
			}
			if info.detail != 0 || send[uint](info.view.Send(sel("subviews")), sel("count")) != 1 {
				t.Errorf("%s help has extra detail or status rows", row.field.path)
			}
			if send[bool](info.popover, sel("isShown")) {
				t.Errorf("%s help is visible before hover", row.field.path)
			}
			info.popover.Send(sel("setAnimates:"), false)
			info.button.Send(sel("mouseEntered:"), objc.ID(0))
			if !send[bool](info.popover, sel("isShown")) || goString(info.label.Send(sel("stringValue"))) != i18n.T(row.hint) {
				t.Errorf("%s hover did not reveal its own help", row.field.path)
			}
			info.button.Send(sel("mouseExited:"), objc.ID(0))
			if send[bool](info.popover, sel("isShown")) {
				t.Errorf("%s help remained visible after hover", row.field.path)
			}
		}
	})
}

func TestSettingsMiddleClickControlsShowIndependentValues(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		fields := map[string]*settingsField{}
		for _, field := range view.fields {
			fields[field.path] = field
		}
		middle, open := fields["content.middleClickAction"], fields["window.middleClick"]
		if middle == nil || open == nil {
			t.Fatal("middle-click controls are missing")
		}
		actions := []string{"disabled", "copy", "paste", "pastePlain"}
		for index, action := range actions {
			for _, enabled := range []bool{false, true} {
				view.apply(presentation.SettingsValues{MiddleClick: enabled, MiddleClickAction: action})
				if objcState(open.control) != boolInt(enabled) {
					t.Errorf("global open state changed for open=%v, action=%q", enabled, action)
				}
				if selected := send[int64](middle.control, sel("indexOfSelectedItem")); selected != int64(index) {
					t.Errorf("middle action does not show %q for open=%v", action, enabled)
				}
				if !send[bool](middle.control, sel("isEnabled")) || !send[bool](open.control, sel("isEnabled")) {
					t.Errorf("middle-click controls disabled each other for open=%v, action=%q", enabled, action)
				}

				*changes = nil
				next := (index + 1) % len(actions)
				middle.control.Send(sel("selectItemAtIndex:"), int64(next))
				settingsPopupChanged(0, 0, middle.control)
				if len(*changes) != 1 || (*changes)[0].Path != "content.middleClickAction" || (*changes)[0].Value != actions[next] {
					t.Errorf("middle-click action emitted %+v, want %q", *changes, actions[next])
				}
				if objcState(open.control) != boolInt(enabled) {
					t.Error("changing middle-click action modified global open switch")
				}
				*changes = nil
				open.control.Send(sel("setState:"), boolInt(!enabled))
				settingsToggleChanged(0, 0, open.control)
				if len(*changes) != 1 || (*changes)[0].Path != "window.middleClick" || (*changes)[0].Value != !enabled {
					t.Errorf("global middle-click open emitted %+v", *changes)
				}
				if send[int64](middle.control, sel("indexOfSelectedItem")) != int64(next) {
					t.Error("changing global open switch modified middle-click action")
				}
			}
		}
	})
}

func TestSettingsMouseActionLabelsFitInBothLanguages(t *testing.T) {
	onMain(func() {
		previous := i18n.Current()
		defer i18n.SetLanguage(string(previous))
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		fields := map[string]*settingsField{}
		for _, field := range view.fields {
			fields[field.path] = field
		}
		view.apply(presentation.SettingsValues{AutoPaste: "doubleClickPaste", MiddleClickAction: "pastePlain", WindowPosition: "followCursor"})
		for _, language := range []string{"en-US", "zh-CN"} {
			i18n.SetLanguage(language)
			view.applyLanguage(language)
			for _, row := range []struct {
				path        string
				title, hint i18n.Key
			}{
				{"window.position", i18n.SettingsPosition, ""},
				{"window.defaultPinned", i18n.SettingsDefaultPinned, i18n.SettingsDefaultPinnedHint},
				{"content.autoPaste", i18n.SettingsClickAction, i18n.SettingsInteractionIntro},
				{"content.middleClickAction", i18n.SettingsMiddleClickAction, i18n.SettingsMiddleClickActionHint},
				{"window.middleClick", i18n.SettingsMiddleClickOpen, i18n.SettingsMiddleClickOpenHint},
			} {
				field := fields[row.path]
				if field == nil {
					t.Fatalf("%s control is missing", row.path)
				}
				control := send[CGRect](field.control, sel("frame"))
				text := i18n.T(row.title)
				labels := field.control.Send(sel("superview")).Send(sel("subviews"))
				found := false
				for index := uint(0); index < send[uint](labels, sel("count")); index++ {
					label := labels.Send(sel("objectAtIndex:"), index)
					if !send[bool](label, sel("isKindOfClass:"), classNSTextField) || goString(label.Send(sel("stringValue"))) != text {
						continue
					}
					found = true
					frame := send[CGRect](label, sel("frame"))
					if width := settingsTextWidth(text, systemFont(13)); width > frame.Size.Width {
						t.Errorf("%s %s label width %.1f is clipped by %.1f", language, row.path, width, frame.Size.Width)
					}
				}
				if !found {
					t.Errorf("%s %s label is missing", language, row.path)
				}
				for _, button := range view.infoButtons {
					if info := settingsInfos[button]; info.key == row.hint {
						if text := goString(info.label.Send(sel("stringValue"))); text != i18n.T(row.hint) {
							t.Errorf("%s %s help = %q, want %q", language, row.path, text, i18n.T(row.hint))
						}
						frame := send[CGRect](button, sel("frame"))
						if frame.Origin.X+frame.Size.Width+settingsInfoButtonGap > control.Origin.X {
							t.Errorf("%s %s help overlaps its control", language, row.path)
						}
					}
				}
			}
			middle := fields["content.middleClickAction"]
			if count := send[uint](middle.control, sel("numberOfItems")); count != 4 {
				t.Errorf("%s middle-click menu has %d items", language, count)
			}
			for index, key := range []i18n.Key{i18n.SettingsDisabled, i18n.MenuCopy, i18n.MenuPaste, i18n.SettingsMiddleClickPastePlain} {
				if text := goString(middle.control.Send(sel("itemTitleAtIndex:"), int64(index))); text != i18n.T(key) {
					t.Errorf("%s middle-click menu option %d = %q, want %q", language, index, text, i18n.T(key))
				}
			}
			if selected := settingsPopupTitle(middle.control); selected != i18n.T(i18n.SettingsMiddleClickPastePlain) {
				t.Errorf("%s middle-click selection = %q", language, selected)
			}
		}
	})
}
