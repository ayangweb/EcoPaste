package presentation

import "testing"

func TestParsePluginEnabledPath(t *testing.T) {
	id, ok := ParsePluginEnabledPath(PluginEnabledPath("wechat-ime"))
	if !ok || id != "wechat-ime" {
		t.Fatalf("ParsePluginEnabledPath = %q, %v", id, ok)
	}
	for _, path := range []string{"plugins..enabled", "plugins.wechat.enabled.extra", "plugins.wechat", "general.autoStart"} {
		if got, ok := ParsePluginEnabledPath(path); ok {
			t.Errorf("ParsePluginEnabledPath(%q) = %q, true; want false", path, got)
		}
	}
	if got := PluginEnabledPath("ocr"); got != "plugins.ocr.enabled" {
		t.Fatalf("PluginEnabledPath = %q", got)
	}
}
