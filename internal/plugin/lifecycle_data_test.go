package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func TestRemoveDataCleansConfigStorageAndState(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "demo", simpleManifest(map[string]any{
		"permissions": []string{pluginapi.PermissionStorage},
		"config":      []any{map[string]any{"key": "token", "type": "string", "title": "Token"}},
	}), nil)
	manager := env.manager(nil)
	ctx := context.Background()
	requireNoError(t, manager.UpdateConfig(ctx, "demo", map[string]any{"token": "secret"}), "update config")
	requireNoError(t, manager.SetEnabled(ctx, "demo", true), "enable")
	waitState(t, manager, "demo", StateRunning)
	if err := manager.RemoveData("demo"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("RemoveData on enabled plugin = %v", err)
	}
	requireNoError(t, manager.SetEnabled(ctx, "demo", false), "disable")

	configPath := filepath.Join(env.config, "demo.json")
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("plugin config missing before cleanup: %v", err)
	}
	storageDir := filepath.Join(env.state, "demo")
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storageDir, "storage.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(env.config, "state.json")); err != nil || !strings.Contains(string(data), "\"demo\"") {
		t.Fatalf("plugin state missing before cleanup: %q, %v", data, err)
	}

	// Mirror uninstall: the plugin directory is gone, Refresh drops the entry
	// and RemoveData clears the remaining persisted files and state entry.
	if err := os.RemoveAll(filepath.Join(env.user, "demo")); err != nil {
		t.Fatal(err)
	}
	requireNoError(t, manager.Refresh(ctx), "refresh after removal")
	requireNoError(t, manager.RemoveData("demo"), "remove data")
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("config still exists after RemoveData: %v", err)
	}
	if _, err := os.Stat(storageDir); !os.IsNotExist(err) {
		t.Fatalf("storage directory still exists after RemoveData: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(env.config, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state stateDocument
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Plugins["demo"]; ok {
		t.Fatalf("plugin state still present after RemoveData: %s", data)
	}
	if err := manager.RemoveData("../bad"); err == nil {
		t.Fatal("invalid plugin id should be rejected")
	}
}
