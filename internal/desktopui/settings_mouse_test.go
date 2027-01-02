package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestInteractionGroupsMouseActionsTogether(t *testing.T) {
	defer i18n.SetLanguage("en-US")
	for _, language := range []string{"en-US", "zh-CN"} {
		for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
			t.Run(fmt.Sprintf("%s/%s", language, os), func(t *testing.T) {
				i18n.SetLanguage(language)
				settingsModel := &fakeSettings{values: presentation.SettingsValues{
					Language: language, AutoPaste: "doubleClickPaste",
				}}
				app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return SettingsWindow(Model{Settings: settingsModel})(cx)
				}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 900))
				app.Press("id:settings-tab-interaction")
				var previousY float64 = -1
				for _, key := range []i18n.Key{
					i18n.SettingsWindowOpen, i18n.SettingsPosition, i18n.SettingsDefaultPinned, i18n.SettingsClearFilters, i18n.SettingsScrollTop,
					i18n.SettingsMouseActions, i18n.SettingsClickAction, i18n.SettingsMiddleClickAction, i18n.SettingsMiddleClickOpen,
					i18n.SettingsInteractionContent, i18n.SettingsCopyThenHide, i18n.SettingsUpdateOnReuse,
					i18n.SettingsAutoFavorite, i18n.SettingsNoteDisplay, i18n.SettingsSounds,
				} {
					node := app.WaitFor(fmt.Sprintf("text:%q", i18n.T(key)), 2*time.Second)
					y := absoluteOriginY(node)
					if y <= previousY {
						t.Fatalf("%s at y=%v should follow the previous section or row at y=%v", key, y, previousY)
					}
					previousY = y
				}
				left := app.Find("text:" + i18n.T(i18n.SettingsClickAction))
				open := app.Find("text:" + i18n.T(i18n.SettingsMiddleClickOpen))
				middle := app.Find("text:" + i18n.T(i18n.SettingsMiddleClickAction))
				leftRow, middleRow, openRow := left.Parent.Parent, middle.Parent.Parent, open.Parent.Parent
				if leftRow.Parent != middleRow.Parent || leftRow.Parent != openRow.Parent {
					t.Fatal("all mouse actions should share one settings card")
				}
				for _, child := range leftRow.Parent.Children {
					if child.Frame.Size.Height > 1 && child != leftRow && child != middleRow && child != openRow {
						t.Fatal("mouse actions card should contain only the left-click action, middle-click action and global middle-click open settings")
					}
				}
				if switches := app.Query(fmt.Sprintf("view:%d >> role:switch", leftRow.Parent.ID)); len(switches) != 1 {
					t.Fatalf("mouse actions card has %d switches, want only the global open switch", len(switches))
				} else if switches[0].Props.Checked {
					t.Fatal("global middle-click open should be unchecked by default")
				}
				if selects := app.Query(fmt.Sprintf("view:%d >> role:combobox", leftRow.Parent.ID)); len(selects) != 2 {
					t.Fatalf("mouse actions card has %d dropdowns, want left and middle actions", len(selects))
				}
				for _, item := range []struct {
					id    string
					title *nsgotest.View
				}{
					{"settings-info-left-click", left},
					{"settings-info-middle-click-action", middle},
					{"settings-info-middle-click-open", open},
				} {
					if len(app.Query(fmt.Sprintf("view:%d >> id:%s", item.title.Parent.ID, item.id))) != 1 {
						t.Fatalf("%s should sit next to its own row title", item.id)
					}
				}
				hint := i18n.T(i18n.SettingsMiddleClickOpenHint)
				if app.Exists("text:" + hint) {
					t.Fatal("global middle-click open hint is visible before hover")
				}
				openSettingsInfo(t, app, "settings-info-middle-click-open", hint)
				if text := app.Find("text:" + hint); text.Parent == nil || len(text.Parent.Children) != 1 {
					t.Fatal("global middle-click open help should contain only its purpose")
				}
				closeSettingsInfo(t, app, hint)
				for _, dark := range []bool{false, true} {
					app.SetEnvironment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Dark: dark})
					app.Settle()
					for _, item := range []struct {
						key i18n.Key
						id  string
					}{
						{i18n.SettingsClickAction, "settings-info-left-click"},
						{i18n.SettingsMiddleClickAction, "settings-info-middle-click-action"},
						{i18n.SettingsMiddleClickOpen, "settings-info-middle-click-open"},
					} {
						title := app.Find(fmt.Sprintf("text:%q", i18n.T(item.key)))
						help := app.Find("id:" + item.id)
						row := title.Parent.Parent
						control := row.Children[1]
						titleRight := absoluteOriginX(title) + float64(title.Frame.Size.Width)
						helpLeft := absoluteOriginX(help)
						helpRight := helpLeft + float64(help.Frame.Size.Width)
						if titleRight > helpLeft || helpRight+10 > absoluteOriginX(control) {
							t.Fatalf("dark=%v %s: title/help/control overlap at %v/%v..%v/%v", dark, item.key, titleRight, helpLeft, helpRight, absoluteOriginX(control))
						}
					}
				}
			})
		}
	}
}

func absoluteOriginX(node *nsgotest.View) float64 {
	var x float64
	for view := node; view != nil; view = view.Parent {
		x += float64(view.Frame.Origin.X)
	}
	return x
}

func TestMouseSettingsApplyIndependently(t *testing.T) {
	type settingCall struct {
		path  string
		value any
	}
	for _, open := range []bool{false, true} {
		for _, action := range []settings.MiddleClickAction{settings.MiddleClickDisabled, settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain} {
			t.Run(fmt.Sprintf("open=%v/action=%s", open, action), func(t *testing.T) {
				settingsModel := &fakeSettings{values: presentation.SettingsValues{
					Language: "en-US", AutoPaste: "doubleClickPaste",
					MiddleClick: open, MiddleClickAction: string(action),
				}}
				calls := make(chan settingCall, 6)
				settingsModel.applyFn = func(path string, value any) {
					switch path {
					case "content.autoPaste":
						settingsModel.values.AutoPaste = value.(string)
					case "window.middleClick":
						settingsModel.values.MiddleClick = value.(bool)
					case "content.middleClickAction":
						settingsModel.values.MiddleClickAction = value.(string)
					}
					calls <- settingCall{path: path, value: value}
				}
				var app *nsgotest.App
				model := Model{Settings: settingsModel}
				model.Post = func(fn func()) { app.Post(fn) }
				app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return SettingsWindow(model)(cx)
				}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 900))
				app.Press("id:settings-tab-interaction")
				openSwitch := func() string {
					title := app.Find(fmt.Sprintf("text:%q", i18n.T(i18n.SettingsMiddleClickOpen)))
					return fmt.Sprintf("view:%d >> role:switch", title.Parent.Parent.ID)
				}
				checkValues := func(wantOpen bool, wantAction settings.MiddleClickAction) {
					t.Helper()
					app.Settle()
					if got := app.Find(openSwitch()).Props.Checked; got != wantOpen {
						t.Fatalf("global middle-click switch checked=%v, want %v", got, wantOpen)
					}
					label := map[settings.MiddleClickAction]i18n.Key{
						settings.MiddleClickDisabled:   i18n.SettingsDisabled,
						settings.MiddleClickCopy:       i18n.MenuCopy,
						settings.MiddleClickPaste:      i18n.MenuPaste,
						settings.MiddleClickPastePlain: i18n.SettingsMiddleClickPastePlain,
					}[wantAction]
					app.WaitFor("id:settings-content-middleClickAction >> text:"+i18n.T(label), 2*time.Second)
					if values := settingsModel.values; values.MiddleClick != wantOpen || values.MiddleClickAction != string(wantAction) {
						t.Fatalf("applied mouse settings open=%v/action=%s, want %v/%s", values.MiddleClick, values.MiddleClickAction, wantOpen, wantAction)
					}
				}
				checkValues(open, action)
				app.Press("id:settings-content-autoPaste")
				app.Press("id:settings-content-autoPaste-3")
				if got := waitEvent(t, app, calls); got.path != "content.autoPaste" || got.value != "singleClickCopy" {
					t.Fatalf("left button applied %+v, want content.autoPaste=singleClickCopy", got)
				}
				app.WaitFor("id:settings-content-autoPaste >> text:"+i18n.T(i18n.SettingsSingleClickCopy), 2*time.Second)
				checkValues(open, action)
				app.Press(openSwitch())
				if got := waitEvent(t, app, calls); got.path != "window.middleClick" || got.value != !open {
					t.Fatalf("open switch applied %+v, want window.middleClick=%v", got, !open)
				}
				checkValues(!open, action)
				// Start after the selected action so each option is changed before
				// returning to the original value.
				actions := []settings.MiddleClickAction{settings.MiddleClickDisabled, settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain}
				selected := 0
				for index, candidate := range actions {
					if candidate == action {
						selected = index
					}
				}
				for offset := 1; offset <= len(actions); offset++ {
					index := (selected + offset) % len(actions)
					nextAction := actions[index]
					app.Press("id:settings-content-middleClickAction")
					for index, key := range []i18n.Key{i18n.SettingsDisabled, i18n.MenuCopy, i18n.MenuPaste, i18n.SettingsMiddleClickPastePlain} {
						app.WaitFor(fmt.Sprintf("id:settings-content-middleClickAction-%d >> text:%q", index, i18n.T(key)), 2*time.Second)
					}
					if app.Exists("id:settings-content-middleClickAction-4") {
						t.Fatal("middle-click dropdown offers an unsupported fifth action")
					}
					app.Press(fmt.Sprintf("id:settings-content-middleClickAction-%d", index))
					if got := waitEvent(t, app, calls); got.path != "content.middleClickAction" || got.value != string(nextAction) {
						t.Fatalf("middle dropdown applied %+v, want content.middleClickAction=%s", got, nextAction)
					}
					checkValues(!open, nextAction)
				}
				if settingsModel.values.AutoPaste != "singleClickCopy" {
					t.Fatal("changing middle-click settings altered the left-click action")
				}
				requireNoEvent(t, app, calls, "unexpected extra mouse-setting change")
			})
		}
	}
}
