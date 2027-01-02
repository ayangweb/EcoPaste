//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestSettingsTabsHaveMetadata(t *testing.T) {
	want := []string{"general", "appearance", "clipboard", "interaction", "shortcuts", "data", "about"}
	if len(settingsTabs) != len(want) {
		t.Fatalf("settings tabs = %d; want %d", len(settingsTabs), len(want))
	}
	for _, name := range want {
		tab, ok := settingsTabs[name]
		if !ok {
			t.Fatalf("settings tab %q is missing", name)
		}
		if tab == "" {
			t.Fatalf("tab %q has no title", name)
		}
	}
}

func TestSettingsPagesMatchNavigation(t *testing.T) {
	want := []string{"general", "appearance", "clipboard", "interaction", "shortcuts", "data", "about"}
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		for _, name := range want {
			if view.tabItems[name] == 0 {
				t.Errorf("settings tab %q has no page", name)
			}
		}
		if len(view.tabItems) != len(want) {
			t.Errorf("settings pages = %d; want %d", len(view.tabItems), len(want))
		}
	})
}

func TestEveryScalarSettingBelongsToOneCategory(t *testing.T) {
	want := map[string]string{
		"general.autoStart":          "general",
		"general.trayIcon":           "general",
		"capture.maxTextMb":          "clipboard",
		"capture.maxImageMb":         "clipboard",
		"capture.keepAllFormats":     "clipboard",
		"appearance.theme":           "appearance",
		"appearance.language":        "appearance",
		"display.density":            "appearance",
		"display.timeFormat":         "appearance",
		"content.sort":               "clipboard",
		"history.retention":          "clipboard",
		"history.maxCount":           "clipboard",
		"history.maxStorageMb":       "clipboard",
		"sensitive.handling":         "data",
		"content.confirmDelete":      "data",
		"window.position":            "interaction",
		"window.defaultPinned":       "interaction",
		"window.clearFiltersOnOpen":  "interaction",
		"window.scrollToTopOnOpen":   "interaction",
		"window.middleClick":         "interaction",
		"content.middleClickAction":  "interaction",
		"content.autoPaste":          "interaction",
		"content.autoFavorite":       "interaction",
		"content.noteDisplay":        "interaction",
		"content.copyThenHideWindow": "interaction",
		"content.updateOnReuse":      "interaction",
		"sounds.copy.enabled":        "interaction",
		"sounds.copy.effect":         "interaction",
		"sounds.paste.enabled":       "interaction",
		"sounds.paste.effect":        "interaction",
	}
	for _, definition := range shortcut.Definitions() {
		want[settings.ShortcutPath(definition.Scope, definition.Action, false)] = "shortcuts"
		want[settings.ShortcutPath(definition.Scope, definition.Action, true)] = "shortcuts"
	}

	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		seen := make(map[string]string, len(want))
		mark := func(path, tab string) {
			t.Helper()
			if expected, ok := want[path]; !ok {
				t.Errorf("unexpected setting %q in category %q", path, tab)
			} else if expected != tab {
				t.Errorf("setting %q belongs to %q, got %q", path, expected, tab)
			}
			if previous, ok := seen[path]; ok {
				t.Errorf("setting %q appears in both %q and %q", path, previous, tab)
			}
			seen[path] = tab
		}
		for _, field := range view.fields {
			mark(field.path, field.tab)
		}
		for _, recorder := range view.shortcutRecorders {
			mark(recorder.path, recorder.tab)
		}
		if view.appsHost == 0 {
			t.Error("clipboard category is missing source-app controls")
		}
		if view.dataDirHint == nil || view.restore == 0 {
			t.Error("data category is missing storage controls")
		}
		if len(seen) != len(want) {
			for path := range want {
				if _, ok := seen[path]; !ok {
					t.Errorf("setting %q is not assigned to a category", path)
				}
			}
		}
	})
}
