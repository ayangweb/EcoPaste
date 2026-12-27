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

func TestParsePluginConfigPath(t *testing.T) {
	id, key, ok := ParsePluginConfigPath(PluginConfigPath("ocr", "endpoint"))
	if !ok || id != "ocr" || key != "endpoint" {
		t.Fatalf("ParsePluginConfigPath = %q, %q, %v", id, key, ok)
	}
	for _, path := range []string{"plugins.ocr.config.", "plugins..config.key", "plugins.ocr.config.a.b", "plugins.ocr.enabled"} {
		if _, _, ok := ParsePluginConfigPath(path); ok {
			t.Errorf("ParsePluginConfigPath(%q) accepted invalid path", path)
		}
	}
}

func TestParsePluginCommandPath(t *testing.T) {
	id, command, ok := ParsePluginCommandPath(PluginCommandPath("wechat-ime", "pair"))
	if !ok || id != "wechat-ime" || command != "pair" {
		t.Fatalf("ParsePluginCommandPath = %q, %q, %v", id, command, ok)
	}
	for _, path := range []string{"plugins.ocr.command.", "plugins..command.status", "plugins.ocr.command.a.b", "plugins.ocr.config.key"} {
		if _, _, ok := ParsePluginCommandPath(path); ok {
			t.Errorf("ParsePluginCommandPath(%q) accepted invalid path", path)
		}
	}
}

func TestParsePluginActionPath(t *testing.T) {
	id, action, ok := ParsePluginActionPath(PluginActionPath("wechat-ime", "install"))
	if !ok || id != "wechat-ime" || action != "install" {
		t.Fatalf("ParsePluginActionPath = %q, %q, %v", id, action, ok)
	}
	for _, path := range []string{"plugins.wechat-ime.action.", "plugins..action.install", "plugins.wechat-ime.enabled", "plugins.wechat-ime.action.bad space"} {
		if _, _, ok := ParsePluginActionPath(path); ok {
			t.Errorf("ParsePluginActionPath(%q) accepted invalid path", path)
		}
	}
}
