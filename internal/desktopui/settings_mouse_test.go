package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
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
					i18n.SettingsWindowOpen, i18n.SettingsPosition, i18n.SettingsClearFilters, i18n.SettingsScrollTop,
					i18n.SettingsMouseActions, i18n.SettingsClickAction, i18n.SettingsMiddleClickEnable,
					i18n.SettingsInteractionContent, i18n.SettingsCopyThenHide, i18n.SettingsUpdateOnReuse,
					i18n.SettingsAutoFavorite, i18n.SettingsShowOriginal, i18n.SettingsSounds,
				} {
					node := app.WaitFor(fmt.Sprintf("text:%q", i18n.T(key)), 2*time.Second)
					y := absoluteOriginY(node)
					if y <= previousY {
						t.Fatalf("%s at y=%v should follow the previous section or row at y=%v", key, y, previousY)
					}
					previousY = y
				}
				left := app.Find("text:" + i18n.T(i18n.SettingsClickAction))
				middle := app.Find("text:" + i18n.T(i18n.SettingsMiddleClickEnable))
				leftRow, middleRow := left.Parent.Parent, middle.Parent.Parent
				if leftRow.Parent != middleRow.Parent {
					t.Fatal("left and middle mouse actions should share one settings card")
				}
				for _, child := range leftRow.Parent.Children {
					if child.Frame.Size.Height > 1 && child != leftRow && child != middleRow {
						t.Fatal("mouse actions card should contain exactly the left and middle button settings")
					}
				}
				for _, item := range []struct {
					id    string
					title *nsgotest.View
				}{
					{"settings-info-left-click", left},
					{"settings-info-middle-click", middle},
				} {
					if len(app.Query(fmt.Sprintf("view:%d >> id:%s", item.title.Parent.ID, item.id))) != 1 {
						t.Fatalf("%s should sit next to its own row title", item.id)
					}
				}
			})
		}
	}
}

func TestMouseSettingsApplyIndependently(t *testing.T) {
	type settingCall struct {
		path  string
		value any
	}
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Language: "en-US", AutoPaste: "doubleClickPaste",
	}}
	calls := make(chan settingCall, 4)
	settingsModel.applyFn = func(path string, value any) {
		switch path {
		case "content.autoPaste":
			settingsModel.values.AutoPaste = value.(string)
		case "window.middleClick":
			settingsModel.values.MiddleClick = value.(bool)
		}
		calls <- settingCall{path: path, value: value}
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-interaction")
	app.Press("id:settings-content-autoPaste")
	app.Press("id:settings-content-autoPaste-3")
	if got := waitEvent(t, app, calls); got.path != "content.autoPaste" || got.value != "singleClickCopy" {
		t.Fatalf("left button applied %+v, want content.autoPaste=singleClickCopy", got)
	}
	app.WaitFor("id:settings-content-autoPaste >> text:"+i18n.T(i18n.SettingsSingleClickCopy), 2*time.Second)
	if settingsModel.values.MiddleClick {
		t.Fatal("changing left-click action enabled middle-click actions")
	}
	for _, enabled := range []bool{true, false} {
		title := app.Find("text:" + i18n.T(i18n.SettingsMiddleClickEnable))
		app.Press(fmt.Sprintf("view:%d >> role:switch", title.Parent.Parent.ID))
		if got := waitEvent(t, app, calls); got.path != "window.middleClick" || got.value != enabled {
			t.Fatalf("middle button applied %+v, want window.middleClick=%v", got, enabled)
		}
		app.Settle()
		if settingsModel.values.AutoPaste != "singleClickCopy" {
			t.Fatal("changing middle-click actions altered the left-click action")
		}
	}
}
