//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// TestSettingsPluginTextInputs guards the custom NSView-backed plugin inputs
// against NSView's read-only tag property. Rendering an installed plugin after
// installation must wire its text fields without aborting on the main thread.
func TestSettingsPluginTextInputs(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.SetProp("values", presentation.SettingsValues{
			Plugins: []presentation.SettingsPlugin{{
				ID:      "ocr",
				Name:    "Image OCR",
				Version: "0.1.0",
				State:   "running",
				Config: []presentation.SettingsPluginField{
					{
						Key: "provider", Type: "select", Title: "Provider", Value: "auto",
						Options: []presentation.SettingsPluginOption{{Value: "auto", Label: "Auto"}},
					},
					{Key: "languages", Type: "string", Title: "Languages", Value: "zh-Hans,en-US"},
					{Key: "apiKey", Type: "password", Title: "API key", Value: "secret"},
					{Key: "enabled", Type: "boolean", Title: "Enabled", Value: true},
				},
				Commands: []presentation.SettingsPluginCommand{{
					ID:    "test",
					Title: "Test",
					Inputs: []presentation.SettingsPluginField{
						{Key: "text", Type: "string", Title: "Text", Value: "hello"},
					},
				}},
			}},
			PluginCatalog: []presentation.SettingsPluginCatalogItem{{
				ID: "ocr", Name: "Image OCR", Installed: true, InstalledVersion: "0.1.0", AvailableVersion: "0.1.0",
			}},
		})
		textFields := 0
		for _, field := range view.fields {
			if field.tab != "plugins" || field.kind != "text" {
				continue
			}
			textFields++
			if field.control == 0 || field.input == nil {
				t.Fatalf("plugin text field %q is not wired", field.path)
			}
		}
		if textFields != 2 {
			t.Fatalf("plugin text fields = %d, want 2", textFields)
		}
		if len(view.commandInputs) != 1 {
			t.Fatalf("plugin command inputs = %d, want 1", len(view.commandInputs))
		}
	})
}

func pluginCatalogInstallTitle(t *testing.T, view *SettingsView, item presentation.SettingsPluginCatalogItem) string {
	t.Helper()
	view.SetProp("values", presentation.SettingsValues{PluginCatalog: []presentation.SettingsPluginCatalogItem{item}})
	var titles []string
	for _, button := range view.pluginButtons {
		binding := settingsPluginActions[button]
		if binding == nil || binding.view != view || binding.id != item.ID || binding.action != "install" {
			continue
		}
		titles = append(titles, goString(button.Send(sel("title"))))
	}
	if len(titles) != 1 {
		t.Fatalf("install/update buttons = %v", titles)
	}
	return titles[0]
}

func TestSettingsPluginCatalogUsesSemverUpdateFlag(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		item := presentation.SettingsPluginCatalogItem{
			ID: "ocr", Name: "Image OCR", Installed: true, InstalledVersion: "1.0.0", AvailableVersion: "1.0.0",
		}
		if got := pluginCatalogInstallTitle(t, view, item); got != i18n.T(i18n.SettingsPluginsReinstall) {
			t.Fatalf("same-version button = %q", got)
		}
		item.AvailableVersion = "0.9.0"
		if got := pluginCatalogInstallTitle(t, view, item); got != i18n.T(i18n.SettingsPluginsReinstall) {
			t.Fatalf("downgrade button = %q", got)
		}
		item.AvailableVersion = "1.1.0"
		item.UpdateAvailable = true
		if got := pluginCatalogInstallTitle(t, view, item); got != i18n.T(i18n.SettingsPluginsUpdate) {
			t.Fatalf("upgrade button = %q", got)
		}
	})
}

func TestPluginControlsRemovedFromFieldList(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.SetProp("values", presentation.SettingsValues{
			Plugins: []presentation.SettingsPlugin{{
				ID: "ocr", Name: "Image OCR",
				Config: []presentation.SettingsPluginField{
					{Key: "languages", Type: "string", Title: "Languages", Value: "zh-Hans,en-US"},
				},
			}},
		})
		pluginFields := 0
		for _, field := range view.fields {
			if field.tab == "plugins" {
				pluginFields++
			}
		}
		if pluginFields == 0 {
			t.Fatal("plugin fields were not registered")
		}
		view.SetProp("values", presentation.SettingsValues{})
		for _, field := range view.fields {
			if field.tab == "plugins" {
				t.Fatalf("stale plugin field retained: %+v", field)
			}
		}
	})
}
