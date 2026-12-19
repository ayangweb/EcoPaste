package plugin

import (
	"encoding/json"
	"strings"
	"testing"
)

func manifestJSON(t *testing.T, value map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func baseManifest() map[string]any {
	return map[string]any{
		"id":         "acme.demo",
		"name":       "Demo",
		"version":    "1.2.3",
		"apiVersion": "1",
		"entry":      "bin/demo",
	}
}

func TestParseManifestFull(t *testing.T) {
	raw := map[string]any{
		"id":             "acme.demo",
		"name":           map[string]string{"en-US": "Demo", "zh-CN": "演示"},
		"description":    map[string]string{"default": "A demo plugin"},
		"version":        "1.2.3",
		"apiVersion":     "1",
		"minHostVersion": ">=2.0.0",
		"author":         "Acme",
		"entry":          map[string]string{"default": "bin/demo", "darwin/arm64": "bin/demo-arm64", "linux": "bin/demo-linux"},
		"permissions":    []string{"clipboard.read", "clipboard.write", "storage", "notifications", "network"},
		"capabilities":   []string{"ocr", "future-cap"},
		"dependencies":   map[string]string{"acme.base": ">=1.0.0"},
		"conflicts":      map[string]string{"acme.old": "<1.0.0"},
		"config": []any{
			map[string]any{"key": "greeting", "type": "string", "title": "Greeting", "default": "hello", "required": true},
			map[string]any{"key": "token", "type": "password", "title": "Token"},
			map[string]any{"key": "template", "type": "text", "title": "Template", "default": "line1\nline2"},
			map[string]any{"key": "enabled", "type": "boolean", "title": "Enabled", "default": true},
			map[string]any{"key": "retries", "type": "number", "title": "Retries", "default": 2, "min": 1, "max": 5},
			map[string]any{
				"key": "engine", "type": "select", "title": "Engine", "default": "system",
				"options": []any{
					map[string]any{"value": "system", "label": map[string]string{"zh-CN": "系统", "en-US": "System"}},
					map[string]any{"value": "custom", "label": "Custom"},
				},
			},
		},
		"commands": []any{
			map[string]any{
				"id": "pair", "title": map[string]string{"zh-CN": "配对", "en-US": "Pair"},
				"inputs": []any{map[string]any{"key": "code", "type": "string", "title": "Code", "required": true}},
			},
		},
		"unknownFutureField": map[string]any{"ignored": true},
	}
	manifest, err := ParseManifest(manifestJSON(t, raw))
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if manifest.Name.Resolve("zh-CN") != "演示" || manifest.Name.Resolve("zh_CN") != "演示" {
		t.Errorf("localized name resolution failed: %q / %q", manifest.Name.Resolve("zh-CN"), manifest.Name.Resolve("zh_CN"))
	}
	if manifest.Name.Resolve("fr-FR") != "Demo" {
		t.Errorf("fallback to en-US failed, got %q", manifest.Name.Resolve("fr-FR"))
	}
	if manifest.Description.Resolve("zh-CN") != "A demo plugin" {
		t.Errorf("default fallback failed, got %q", manifest.Description.Resolve("zh-CN"))
	}
	if entry, ok := manifest.Entry.Resolve("darwin", "arm64"); !ok || entry != "bin/demo-arm64" {
		t.Errorf("darwin/arm64 entry = %q %v", entry, ok)
	}
	if entry, ok := manifest.Entry.Resolve("linux", "amd64"); !ok || entry != "bin/demo-linux" {
		t.Errorf("linux entry = %q %v", entry, ok)
	}
	if entry, ok := manifest.Entry.Resolve("windows", "amd64"); !ok || entry != "bin/demo" {
		t.Errorf("default entry = %q %v", entry, ok)
	}
	if !manifest.HasPermission("clipboard.read") || manifest.HasPermission("history.write") {
		t.Error("HasPermission mismatch")
	}
	if !manifest.HasCapability("ocr") || manifest.HasCapability("nope") {
		t.Error("HasCapability mismatch")
	}
	if constraint := manifest.parsedDependencies["acme.base"]; !constraint.Match(Version{Major: 1, Minor: 5}) {
		t.Error("dependency constraint not parsed")
	}
	if manifest.parsedMinHost == nil || manifest.parsedMinHost.Match(Version{Major: 1}) {
		t.Error("minHostVersion not parsed")
	}
	command, ok := manifest.Command("pair")
	if !ok || command.Title.Resolve("zh-CN") != "配对" || len(command.Inputs) != 1 {
		t.Errorf("command = %+v ok=%v", command, ok)
	}
	option := manifest.Config[5].Options[0]
	if option.Label.Resolve("zh-CN") != "系统" || option.Label.Resolve("en-US") != "System" {
		t.Errorf("option label resolution failed")
	}
}

func TestEntryResolvePlainString(t *testing.T) {
	var entry EntryPath
	if err := json.Unmarshal([]byte(`"bin/plugin"`), &entry); err != nil {
		t.Fatal(err)
	}
	if value, ok := entry.Resolve("windows", "amd64"); !ok || value != "bin/plugin" {
		t.Fatalf("Resolve = %q %v", value, ok)
	}
	var missing EntryPath
	if err := json.Unmarshal([]byte(`{"darwin/arm64": "bin/p"}`), &missing); err != nil {
		t.Fatal(err)
	}
	if _, ok := missing.Resolve("linux", "amd64"); ok {
		t.Fatal("expected no entry for linux/amd64")
	}
}

func TestParseManifestRejectsInvalid(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"missing id", func(m map[string]any) { delete(m, "id") }, "invalid plugin id"},
		{"bad id uppercase", func(m map[string]any) { m["id"] = "BadID" }, "invalid plugin id"},
		{"bad id traversal", func(m map[string]any) { m["id"] = "a..b" }, "invalid plugin id"},
		{"missing name", func(m map[string]any) { delete(m, "name") }, "name is required"},
		{"empty name", func(m map[string]any) { m["name"] = "" }, "name is required"},
		{"bad version", func(m map[string]any) { m["version"] = "1.0" }, "invalid version"},
		{"missing apiVersion", func(m map[string]any) { delete(m, "apiVersion") }, "apiVersion is required"},
		{"incompatible apiVersion", func(m map[string]any) { m["apiVersion"] = "2" }, "requires plugin API 2"},
		{"bad minHostVersion", func(m map[string]any) { m["minHostVersion"] = ">>1" }, "invalid minHostVersion"},
		{"missing entry", func(m map[string]any) { delete(m, "entry") }, "entry is required"},
		{"entry escape", func(m map[string]any) { m["entry"] = "../evil" }, "escapes the plugin directory"},
		{"entry absolute", func(m map[string]any) { m["entry"] = "/usr/bin/evil" }, "must be relative"},
		{"entry backslash", func(m map[string]any) { m["entry"] = `bin\evil` }, "forward slashes"},
		{"entry uncleaned", func(m map[string]any) { m["entry"] = "bin/../evil" }, "escapes the plugin directory"},
		{"entry drive", func(m map[string]any) { m["entry"] = "C:/evil.exe" }, "forward slashes"},
		{"unknown permission", func(m map[string]any) { m["permissions"] = []string{"root"} }, "unknown permission"},
		{"duplicate permission", func(m map[string]any) { m["permissions"] = []string{"storage", "storage"} }, "duplicate permission"},
		{"bad capability", func(m map[string]any) { m["capabilities"] = []string{"Bad Cap"} }, "invalid capability"},
		{"duplicate capability", func(m map[string]any) { m["capabilities"] = []string{"ocr", "ocr"} }, "duplicate capability"},
		{"self dependency", func(m map[string]any) { m["dependencies"] = map[string]string{"acme.demo": ">=1.0.0"} }, "depend on itself"},
		{"bad dependency constraint", func(m map[string]any) { m["dependencies"] = map[string]string{"acme.base": ">=x"} }, "dependency acme.base"},
		{"self conflict", func(m map[string]any) { m["conflicts"] = map[string]string{"acme.demo": "*"} }, "conflict with itself"},
		{"bad conflict", func(m map[string]any) { m["conflicts"] = map[string]string{"BAD": "*"} }, "invalid conflict id"},
		{"config bad key", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "1x", "type": "string", "title": "X"}}
		}, "invalid key"},
		{"config unknown type", func(m map[string]any) { m["config"] = []any{map[string]any{"key": "x", "type": "json", "title": "X"}} }, "unsupported type"},
		{"config missing title", func(m map[string]any) { m["config"] = []any{map[string]any{"key": "x", "type": "string"}} }, "title is required"},
		{"config duplicate key", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "string", "title": "X"}, map[string]any{"key": "x", "type": "boolean", "title": "X"}}
		}, "duplicate config key"},
		{"config select without options", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "select", "title": "X"}}
		}, "requires options"},
		{"config select duplicate options", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "select", "title": "X", "options": []any{map[string]any{"value": "a", "label": "A"}, map[string]any{"value": "a", "label": "B"}}}}
		}, "unique"},
		{"config options on string", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "string", "title": "X", "options": []any{map[string]any{"value": "a", "label": "A"}}}}
		}, "only valid for select"},
		{"config bad default", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "number", "title": "X", "default": "not-number"}}
		}, "invalid default"},
		{"config default out of range", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "number", "title": "X", "default": 9, "max": 5}}
		}, "invalid default"},
		{"config default not option", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "select", "title": "X", "default": "c", "options": []any{map[string]any{"value": "a", "label": "A"}}}}
		}, "invalid default"},
		{"config min greater than max", func(m map[string]any) {
			m["config"] = []any{map[string]any{"key": "x", "type": "number", "title": "X", "min": 5, "max": 1}}
		}, "min is greater than max"},
		{"command bad id", func(m map[string]any) { m["commands"] = []any{map[string]any{"id": "Bad", "title": "X"}} }, "invalid command id"},
		{"command missing title", func(m map[string]any) { m["commands"] = []any{map[string]any{"id": "pair"}} }, "title is required"},
		{"command duplicate", func(m map[string]any) {
			m["commands"] = []any{map[string]any{"id": "pair", "title": "A"}, map[string]any{"id": "pair", "title": "B"}}
		}, "duplicate command id"},
		{"command duplicate input", func(m map[string]any) {
			m["commands"] = []any{map[string]any{"id": "pair", "title": "A", "inputs": []any{
				map[string]any{"key": "code", "type": "string", "title": "Code"},
				map[string]any{"key": "code", "type": "string", "title": "Code"},
			}}}
		}, "duplicate input"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := baseManifest()
			tc.mutate(manifest)
			_, err := ParseManifest(manifestJSON(t, manifest))
			if err == nil {
				t.Fatalf("expected error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestLocalizedTextResolveFallbacks(t *testing.T) {
	var text LocalizedText
	if err := json.Unmarshal([]byte(`{"fr": "Bonjour", "en": "Hello"}`), &text); err != nil {
		t.Fatal(err)
	}
	if got := text.Resolve("fr-CA"); got != "Bonjour" {
		t.Errorf("primary language lookup = %q", got)
	}
	if got := text.Resolve("de-DE"); got != "Hello" {
		t.Errorf("en fallback = %q", got)
	}
	var sorted LocalizedText
	if err := json.Unmarshal([]byte(`{"ja": "やあ", "de": "Hallo"}`), &sorted); err != nil {
		t.Fatal(err)
	}
	if got := sorted.Resolve("es"); got != "Hallo" {
		t.Errorf("deterministic fallback = %q", got)
	}
}
