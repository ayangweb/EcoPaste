//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

func newTestSettingsView(t *testing.T) (*SettingsView, *[]presentation.SettingsChange) {
	t.Helper()
	var changes []presentation.SettingsChange
	view := newSettings(settingsEmitterFunc(func(_ string, data any) {
		if change, ok := data.(presentation.SettingsChange); ok {
			changes = append(changes, change)
		}
	}))
	t.Cleanup(func() { onMain(view.Close) })
	return view, &changes
}

type settingsEmitterFunc func(name string, data any)

func (f settingsEmitterFunc) Emit(name string, data any) { f(name, data) }

func settingsControlPaths() map[string]bool {
	paths := []string{
		"general.autoStart", "general.trayIcon",
		"capture.maxTextMb", "capture.maxImageMb",
		"appearance.theme", "appearance.language",
		"content.copyThenHideWindow", "content.sort", "window.position",
		"display.density", "window.clearFiltersOnOpen",
		"window.scrollToTopOnOpen", "window.compactCategories",
		"content.autoFavorite", "content.showOriginalPreview",
		"content.autoPaste",
		"sounds.copy.enabled", "sounds.copy.effect", "sounds.paste.enabled", "sounds.paste.effect",
		"history.retention", "history.maxCount", "history.maxStorageMb",
		"sensitive.handling", "content.confirmDelete",
	}
	for _, action := range shortcut.Actions() {
		paths = append(paths, shortcut.ActionEnabledPath(action.ID))
		if action.Customizable {
			paths = append(paths, shortcut.ActionPath(action.ID))
		}
	}
	want := make(map[string]bool, len(paths))
	for _, path := range paths {
		want[path] = true
	}
	return want
}

func TestSettingsControlsEmitTheirOwnPath(t *testing.T) {
	onMain(func() { testSettingsControlsEmitTheirOwnPath(t) })
}

func testSettingsControlsEmitTheirOwnPath(t *testing.T) {
	view, changes := newTestSettingsView(t)
	if view == nil {
		return
	}
	want := settingsControlPaths()
	view.apply(presentation.SettingsValues{
		CopySound:  presentation.SoundSettings{Enabled: true, Effect: "tap"},
		PasteSound: presentation.SoundSettings{Enabled: true, Effect: "drop"},
	})
	seen := map[string]bool{}
	record := func(path string) {
		t.Helper()
		if !want[path] {
			t.Errorf("unexpected control path %q", path)
		}
		if seen[path] {
			t.Errorf("duplicate control path %q", path)
		}
		seen[path] = true
	}

	for _, field := range view.fields {
		*changes = nil
		switch field.kind {
		case "bool":
			field.control.Send(sel("setState:"), int64(1))
			settingsToggleChanged(0, 0, field.control)
		case "popup":
			index := len(field.choices) - 1
			if field.sound != nil {
				index = 2 // Select a preset, not a menu command.
			}
			field.control.Send(sel("selectItemAtIndex:"), int64(index))
			settingsPopupChanged(0, 0, field.control)
		}
		if len(*changes) != 1 {
			t.Errorf("%s emitted %d changes", field.path, len(*changes))
			continue
		}
		if change := (*changes)[0]; change.Path != field.path {
			t.Errorf("control for %q emitted %q", field.path, change.Path)
		}
		record(field.path)
	}
	for _, recorder := range view.shortcutRecorders {
		if !recorder.editable {
			*changes = nil
			recorder.beginRecording()
			if len(*changes) != 0 || recorder.recording {
				t.Errorf("fixed shortcut %q accepted recording", recorder.path)
			}
		} else {
			*changes = nil
			recorder.recording = true
			recorder.submitRecording("Alt+J")
			if len(*changes) != 1 || (*changes)[0].Path != recorder.path {
				t.Errorf("shortcut recorder %q emitted %+v", recorder.path, *changes)
			}
			recorder.recording = false
			record(recorder.path)
		}
		*changes = nil
		recorder.resetBinding()
		if len(*changes) != 1 || (*changes)[0].Path != shortcut.ActionResetPath(recorder.action.ID) || (*changes)[0].Value != true {
			t.Errorf("shortcut reset %q emitted %+v", recorder.action.ID, *changes)
		}
	}
	for path := range want {
		if !seen[path] {
			t.Errorf("no control for %q", path)
		}
	}
}

func TestSettingsControlsShowLoadedValues(t *testing.T) {
	onMain(func() { testSettingsControlsShowLoadedValues(t) })
}

func testSettingsControlsShowLoadedValues(t *testing.T) {
	view, _ := newTestSettingsView(t)
	if view == nil {
		return
	}
	values := presentation.SettingsValues{
		AutoStart:           true,
		TrayIcon:            true,
		MaxTextMB:           16,
		MaxImageMB:          200,
		AutoFavorite:        true,
		ShowOriginalPreview: true,
		Theme:               "dark",
		Language:            "en-US",
		CopyThenHideWindow:  true,
		CopySound:           presentation.SoundSettings{Enabled: true, Effect: "chime"},
		PasteSound:          presentation.SoundSettings{Effect: "drop"},
		AutoPaste:           "singleClickPaste",
		ConfirmDelete:       false,
		Sort:                "useCountDesc",
		WindowPosition:      "center",
		ClearFiltersOnOpen:  true,
		ScrollToTopOnOpen:   true,
		Density:             "compact",
		SecretHandling:      "show",
		Retention:           "7d",
		MaxCount:            5000,
		MaxStorageMB:        4096,
		Shortcuts: map[string]shortcut.Value{
			shortcut.GlobalOpenClipboard:  {Binding: "Alt+J", Enabled: true, Custom: true},
			shortcut.GlobalOpenPreference: {Binding: "Alt+X", Enabled: true},
		},
	}
	view.SetProp("values", values)
	for _, field := range view.fields {
		switch field.kind {
		case "bool":
			want := boolInt(field.get(values).(bool))
			if got := objcState(field.control); got != want {
				t.Errorf("%s = %d, want %d", field.path, got, want)
			}
		case "popup":
			want := field.get(values).(string)
			index := int(objc.Send[int64](field.control, sel("indexOfSelectedItem")))
			if index < 0 || index >= len(field.options) || field.options[index] != want {
				t.Errorf("%s selection = %d of %v, want %q", field.path, index, field.options, want)
			}
		}
	}
	for _, recorder := range view.shortcutRecorders {
		switch recorder.path {
		case "shortcuts.openClipboard":
			if recorder.value != "Alt+J" {
				t.Errorf("open clipboard shortcut = %q", recorder.value)
			}
		case "shortcuts.openPreference":
			if recorder.value != "Alt+X" {
				t.Errorf("open preference shortcut = %q", recorder.value)
			}
		}
	}
}

func TestSettingsShortcutResetButtonTooltip(t *testing.T) {
	onMain(func() {
		view, _ := newTestSettingsView(t)
		if view == nil {
			return
		}
		want := i18n.T(i18n.SettingsShortcutResetHelp)
		for _, recorder := range view.shortcutRecorders {
			if got := goString(recorder.reset.Send(sel("toolTip"))); got != want {
				t.Errorf("%s reset tooltip = %q, want %q", recorder.action.ID, got, want)
			}
			if got := goString(recorder.reset.Send(sel("accessibilityHelp"))); got != want {
				t.Errorf("%s reset help = %q, want %q", recorder.action.ID, got, want)
			}
		}
	})
}

func objcState(control objc.ID) int64 {
	return objc.Send[int64](control, sel("state"))
}
