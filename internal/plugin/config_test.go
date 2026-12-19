package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func testConfigFields(t *testing.T) []ConfigField {
	t.Helper()
	raw := `[
		{"key":"greeting","type":"string","title":"Greeting","default":"hello","required":true},
		{"key":"retries","type":"number","title":"Retries","default":2,"min":1,"max":5},
		{"key":"enabled","type":"boolean","title":"Enabled","default":true},
		{"key":"mode","type":"select","title":"Mode","default":"a","options":[{"value":"a","label":"A"},{"value":"b","label":"B"}]},
		{"key":"token","type":"password","title":"Token"},
		{"key":"template","type":"text","title":"Template"}
	]`
	var fields []ConfigField
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func TestResolveConfig(t *testing.T) {
	fields := testConfigFields(t)
	resolved, err := resolveConfig(fields, map[string]any{"greeting": "hi", "unknown": 1})
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	want := map[string]any{
		"greeting": "hi", "retries": float64(2), "enabled": true, "mode": "a", "token": "", "template": "",
	}
	for key, expected := range want {
		if resolved[key] != expected {
			t.Errorf("resolved[%q] = %#v, want %#v", key, resolved[key], expected)
		}
	}
	if _, exists := resolved["unknown"]; exists {
		t.Error("unknown key should be dropped")
	}

	if _, err := resolveConfig(fields, map[string]any{"greeting": "   "}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Errorf("blank required value error = %v", err)
	}
	if _, err := resolveConfig(fields, map[string]any{"retries": float64(9)}); err == nil || !strings.Contains(err.Error(), "<= 5") {
		t.Errorf("range error = %v", err)
	}
	if _, err := resolveConfig(fields, map[string]any{"mode": "c"}); err == nil || !strings.Contains(err.Error(), "options") {
		t.Errorf("option error = %v", err)
	}
	if _, err := resolveConfig(fields, map[string]any{"greeting": 12}); err == nil || !strings.Contains(err.Error(), "string") {
		t.Errorf("type error = %v", err)
	}
	requiredNoDefault := []ConfigField{{Key: "token", Type: pluginapi.ConfigTypePassword, Title: mustText("Token"), Required: true}}
	if _, err := resolveConfig(requiredNoDefault, nil); err == nil || !strings.Contains(err.Error(), "required") {
		t.Errorf("missing required error = %v", err)
	}
}

func mustText(value string) LocalizedText {
	var text LocalizedText
	_ = text.UnmarshalJSON([]byte(`"` + value + `"`))
	return text
}

func TestApplyConfigPatch(t *testing.T) {
	fields := testConfigFields(t)
	current := map[string]any{"greeting": "hi", "retries": float64(2), "enabled": true, "mode": "a", "token": "", "template": ""}
	updated, err := applyConfigPatch(fields, current, map[string]any{"retries": 4, "mode": "b"})
	if err != nil {
		t.Fatalf("applyConfigPatch: %v", err)
	}
	if updated["retries"] != float64(4) || updated["mode"] != "b" || updated["greeting"] != "hi" {
		t.Errorf("updated = %#v", updated)
	}
	if current["retries"] != float64(2) {
		t.Error("current map must not be mutated")
	}
	if _, err := applyConfigPatch(fields, current, map[string]any{"nope": "x"}); err == nil || !strings.Contains(err.Error(), "unknown config key") {
		t.Errorf("unknown key error = %v", err)
	}
	if _, err := applyConfigPatch(fields, current, map[string]any{"greeting": "  "}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Errorf("blank required error = %v", err)
	}
	if _, err := applyConfigPatch(fields, current, map[string]any{"token": strings.Repeat("x", 5000)}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("length error = %v", err)
	}
}

func TestResolveCommandInput(t *testing.T) {
	fields := []ConfigField{
		{Key: "code", Type: pluginapi.ConfigTypeString, Title: mustText("Code"), Required: true},
		{Key: "attempts", Type: pluginapi.ConfigTypeNumber, Title: mustText("Attempts"), Default: []byte(`2`), Min: ptrFloat(1), Max: ptrFloat(3)},
	}
	input, err := resolveCommandInput(fields, map[string]any{"code": "123456"})
	if err != nil {
		t.Fatal(err)
	}
	if input["code"] != "123456" || input["attempts"] != float64(2) {
		t.Errorf("input = %#v", input)
	}
	if _, err := resolveCommandInput(fields, map[string]any{}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Errorf("missing required error = %v", err)
	}
	if _, err := resolveCommandInput(fields, map[string]any{"code": "1", "extra": true}); err == nil || !strings.Contains(err.Error(), "unknown input") {
		t.Errorf("unknown input error = %v", err)
	}
}

func ptrFloat(value float64) *float64 { return &value }

func TestConfigStoreRoundTripAndPermissions(t *testing.T) {
	dir := t.TempDir()
	store := newConfigStore(filepath.Join(dir, "config"), filepath.Join(dir, "state"))
	if err := store.saveConfig("acme.demo", map[string]any{"greeting": "hi", "retries": float64(3)}); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}
	loaded, err := store.loadConfig("acme.demo")
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if loaded["greeting"] != "hi" || loaded["retries"] != float64(3) {
		t.Errorf("loaded config = %#v", loaded)
	}
	if missing, err := store.loadConfig("acme.missing"); err != nil || len(missing) != 0 {
		t.Errorf("missing config = %#v err=%v", missing, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(store.configPath("acme.demo"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("config file mode = %o, want 600", info.Mode().Perm())
		}
		dirInfo, _ := os.Stat(store.configDir)
		if dirInfo.Mode().Perm() != 0o700 {
			t.Errorf("config dir mode = %o, want 700", dirInfo.Mode().Perm())
		}
	}

	state := stateDocument{Version: 1, Plugins: map[string]pluginStateEntry{
		"acme.demo": {Enabled: true, GrantedPermissions: []string{"storage", "clipboard.read"}},
	}}
	if err := store.saveState(state); err != nil {
		t.Fatalf("saveState: %v", err)
	}
	loadedState, err := store.loadState()
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if entry := loadedState.Plugins["acme.demo"]; !entry.Enabled || len(entry.GrantedPermissions) != 2 {
		t.Errorf("loaded state = %+v", entry)
	}

	storage := map[string]json.RawMessage{
		"key": json.RawMessage(`{"n":1}`),
	}
	if err := store.saveStorage("acme.demo", storage); err != nil {
		t.Fatalf("saveStorage: %v", err)
	}
	loadedStorage, err := store.loadStorage("acme.demo")
	if err != nil {
		t.Fatalf("loadStorage: %v", err)
	}
	var decoded map[string]int
	if err := json.Unmarshal(loadedStorage["key"], &decoded); err != nil || decoded["n"] != 1 {
		t.Errorf("loaded storage = %s err=%v", loadedStorage["key"], err)
	}

	if _, err := newConfigStore(filepath.Join(dir, "config"), "").loadState(); err != nil {
		t.Errorf("empty store loadState: %v", err)
	}
	_ = time.Now()
}
