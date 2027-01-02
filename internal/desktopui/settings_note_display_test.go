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

func TestNoteDisplaySettingsShareContentProcessingCard(t *testing.T) {
	defer i18n.SetLanguage("en-US")
	for _, language := range []string{"en-US", "zh-CN"} {
		for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
			t.Run(fmt.Sprintf("%s/%s", language, os), func(t *testing.T) {
				i18n.SetLanguage(language)
				model := &fakeSettings{values: presentation.SettingsValues{Language: language, NoteDisplay: string(settings.NoteDisplayHover)}}
				app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return SettingsWindow(Model{Settings: model})(cx)
				}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 900))
				app.Press("id:settings-tab-interaction")
				if selectView := app.Find("id:settings-content-noteDisplay"); selectView.Props.Label != i18n.T(i18n.SettingsNoteDisplay) {
					t.Fatalf("note display combobox label=%q", selectView.Props.Label)
				}
				keys := []i18n.Key{i18n.SettingsCopyThenHide, i18n.SettingsUpdateOnReuse, i18n.SettingsAutoFavorite, i18n.SettingsNoteDisplay}
				var card *nsgotest.View
				previousY := -1.0
				for _, key := range keys {
					title := app.WaitFor(fmt.Sprintf("text:%q", i18n.T(key)), time.Second)
					row := title.Parent.Parent
					if card == nil {
						card = row.Parent
					}
					if row.Parent != card || absoluteOriginY(title) <= previousY {
						t.Fatalf("%s is outside the content-processing card or its expected order", key)
					}
					previousY = absoluteOriginY(title)
				}
				rows := 0
				for _, child := range card.Children {
					if child.Frame.Size.Height > 1 {
						rows++
					}
				}
				if rows != 4 {
					t.Fatalf("content-processing card has %d rows, want 4", rows)
				}
				if selects := app.Query(fmt.Sprintf("view:%d >> role:combobox", card.ID)); len(selects) != 1 {
					t.Fatalf("content-processing card has %d dropdowns, want one note-display control", len(selects))
				}
				for _, dark := range []bool{false, true} {
					app.SetEnvironment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Dark: dark})
					app.WaitFor("id:settings-content-noteDisplay >> text:"+i18n.T(i18n.SettingsNoteDisplayHover), time.Second)
					title := app.Find(fmt.Sprintf("text:%q", i18n.T(i18n.SettingsNoteDisplay)))
					help := app.Find("id:settings-info-note-display")
					control := title.Parent.Parent.Children[1]
					if absoluteOriginX(title)+float64(title.Frame.Size.Width) > absoluteOriginX(help) || absoluteOriginX(help)+float64(help.Frame.Size.Width)+10 > absoluteOriginX(control) {
						t.Fatalf("note display overlaps its help or control, dark=%v", dark)
					}
					hint := i18n.T(i18n.SettingsNoteDisplayHint)
					if app.Exists("text:" + hint) {
						t.Fatal("note-display help is visible before its question mark is opened")
					}
					openSettingsInfo(t, app, "settings-info-note-display", hint)
					if text := app.Find("text:" + hint); text.Parent == nil || len(text.Parent.Children) != 1 {
						t.Fatal("note-display help contains extra status or detail rows")
					}
					closeSettingsInfo(t, app, hint)
					app.Focus("id:settings-info-note-display")
					app.WaitFor("text:"+hint, time.Second)
					app.Key("escape")
					app.WaitForGone("text:"+hint, time.Second)
				}
			})
		}
	}
}

func TestNoteDisplaySettingsApplyThreeExclusiveModes(t *testing.T) {
	defer i18n.SetLanguage("en-US")
	type change struct {
		path  string
		value any
	}
	choices := []struct {
		mode  settings.NoteDisplay
		label i18n.Key
	}{
		{settings.NoteDisplayBoth, i18n.SettingsNoteDisplayBoth},
		{settings.NoteDisplayHover, i18n.SettingsNoteDisplayHover},
		{settings.NoteDisplayOnly, i18n.SettingsNoteDisplayOnly},
	}
	for _, language := range []string{"en-US", "zh-CN"} {
		for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
			t.Run(fmt.Sprintf("%s/%s", language, os), func(t *testing.T) {
				i18n.SetLanguage(language)
				model := &fakeSettings{values: presentation.SettingsValues{Language: language, NoteDisplay: string(settings.NoteDisplayHover)}}
				changes := make(chan change, len(choices))
				model.applyFn = func(path string, value any) { changes <- change{path, value} }
				var app *nsgotest.App
				viewModel := Model{Settings: model, Post: func(fn func()) { app.Post(fn) }}
				app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return SettingsWindow(viewModel)(cx)
				}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(480, 900))
				app.Press("id:settings-tab-interaction")
				app.WaitFor("id:settings-content-noteDisplay >> text:"+i18n.T(i18n.SettingsNoteDisplayHover), time.Second)
				for _, index := range []int{0, 2, 1} {
					app.Press("id:settings-content-noteDisplay")
					for optionIndex, choice := range choices {
						app.WaitFor(fmt.Sprintf("id:settings-content-noteDisplay-%d >> text:%q", optionIndex, i18n.T(choice.label)), time.Second)
					}
					app.Press(fmt.Sprintf("id:settings-content-noteDisplay-%d", index))
					choice := choices[index]
					if got := waitEvent(t, app, changes); got.path != "content.noteDisplay" || got.value != string(choice.mode) {
						t.Fatalf("note display applied %+v, want %s", got, choice.mode)
					}
					app.WaitFor("id:settings-content-noteDisplay >> text:"+i18n.T(choice.label), time.Second)
				}
				requireNoEvent(t, app, changes, "changing note display applied an additional setting")
			})
		}
	}
}
