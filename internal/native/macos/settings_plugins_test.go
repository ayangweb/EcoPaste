//go:build darwin

package macos

import (
	"testing"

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
