//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

func TestNativeShiftRecorderCommitsOnKeyOrModifierRelease(t *testing.T) {
	onMain(func() {
		var changes []presentation.SettingsChange
		view := newSettings(settingsEmitterFunc(func(_ string, value any) {
			if change, ok := value.(presentation.SettingsChange); ok {
				changes = append(changes, change)
			}
		}))
		defer view.Close()
		for _, action := range []shortcut.Action{shortcut.OpenClipboard, shortcut.Copy} {
			scope := shortcut.ScopeGlobal
			if action == shortcut.Copy {
				scope = shortcut.ScopeWindow
			}
			path := settings.ShortcutPath(scope, action, false)
			recorder := view.shortcutRecorder(path)
			for _, key := range []uint16{keyC, keyReturn, keySpace, key1, 44, keyEscape} {
				for _, releaseShift := range []bool{false, true} {
					changes = nil
					recorder.beginRecording()
					event := interactionKeyEvent(0, key, shiftModifier, false)
					recorder.control.Send(sel("keyDown:"), event)
					if len(changes) != 0 {
						t.Fatal("recorder committed before a key was released")
					}
					if releaseShift {
						recorder.control.Send(sel("flagsChanged:"), interactionKeyEvent(0, key, 0, false))
					} else {
						recorder.control.Send(sel("keyUp:"), event)
					}
					want := "Shift+" + shortcutKeyName(key)
					if len(changes) != 1 || changes[0].Path != path || changes[0].Value != want {
						t.Fatalf("%s releaseShift=%v recorded %+v, want %s", path, releaseShift, changes, want)
					}
					view.Command("shortcutAccepted", changes[0])
					text, _, _ := recorder.presentation()
					if recorder.recording || text != formatShortcutGlyphs(want) {
						t.Errorf("accepted %s still recording=%v, display=%q", want, recorder.recording, text)
					}
				}
			}
		}
	})
}

func TestShiftShortcutRuleHelpStaysBehindQuestionButtons(t *testing.T) {
	onMain(func() {
		previous := i18n.Current()
		defer i18n.SetLanguage(string(previous))
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.selectTab("shortcuts")
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: settingsWidth, Height: 680}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		window.Send(sel("orderFront:"), objc.ID(0))
		for _, language := range []string{"en-US", "zh-CN"} {
			i18n.SetLanguage(language)
			view.applyLanguage(language)
			for _, key := range []i18n.Key{i18n.SettingsShortcutRule, i18n.SettingsShortcutRuleWindow} {
				var info *settingsInfo
				for _, button := range view.infoButtons {
					if candidate := settingsInfos[button]; candidate.key == key {
						info = candidate
					}
				}
				if info == nil {
					t.Fatalf("%s has no question button", key)
				}
				if send[bool](info.popover, sel("isShown")) || info.detail != 0 ||
					send[uint](info.view.Send(sel("subviews")), sel("count")) != 1 {
					t.Errorf("%s has visible help or extra status rows", key)
				}
				info.popover.Send(sel("setAnimates:"), false)
				info.button.Send(sel("mouseEntered:"), objc.ID(0))
				text := goString(info.label.Send(sel("stringValue")))
				if !send[bool](info.popover, sel("isShown")) || text != i18n.T(key) || !strings.Contains(text, "Shift") {
					t.Errorf("%s/%s did not reveal localized Shift rules: %q", language, key, text)
				}
				info.button.Send(sel("mouseExited:"), objc.ID(0))
				if send[bool](info.popover, sel("isShown")) {
					t.Errorf("%s remained visible after hover", key)
				}
			}
		}
	})
}
