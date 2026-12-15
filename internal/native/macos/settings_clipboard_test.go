//go:build darwin

package macos

import (
	"slices"
	"testing"
)

func TestSettingsNumericOptionSets(t *testing.T) {
	want := map[string][]string{
		"capture.maxTextMb":    {"0", "1", "2", "4", "8", "16", "32"},
		"capture.maxImageMb":   {"0", "10", "25", "50", "100", "200"},
		"history.retention":    {"forever", "1d", "7d", "1mo", "3mo", "365d"},
		"history.maxCount":     {"0", "500", "1000", "2000", "5000", "10000"},
		"history.maxStorageMb": {"0", "1024", "2048", "4096", "8192", "16384"},
	}

	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		seen := map[string]bool{}
		for _, field := range view.fields {
			options, ok := want[field.path]
			if !ok {
				continue
			}
			seen[field.path] = true
			if !slices.Equal(field.options, options) {
				t.Errorf("%s options = %v, want %v", field.path, field.options, options)
			}
			if len(field.options) < 4 || len(field.options) > 7 {
				t.Errorf("%s has %d options, outside the balanced range", field.path, len(field.options))
			}
		}
		for path := range want {
			if !seen[path] {
				t.Errorf("missing numeric option field %s", path)
			}
		}
	})
}
