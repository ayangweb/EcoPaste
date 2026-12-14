//go:build darwin

package macos

import "testing"

func TestParseSystemVersion(t *testing.T) {
	for _, test := range []struct {
		text    string
		version string
		build   string
	}{
		{"Version 26.1 (Build 25B78)", "26.1", "25B78"},
		{"Version 15.2", "15.2", ""},
		{"15.2", "15.2", ""},
		{"", "", ""},
		{"Version ", "", ""},
		{"Custom build", "Custom build", ""},
	} {
		version, build := parseSystemVersion(test.text)
		if version != test.version || build != test.build {
			t.Errorf("parseSystemVersion(%q) = %q, %q; want %q, %q",
				test.text, version, build, test.version, test.build)
		}
	}
}
