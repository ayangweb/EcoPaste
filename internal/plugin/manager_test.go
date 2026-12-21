package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func simpleManifest(extra map[string]any) map[string]any {
	manifest := map[string]any{
		"commands":    testCommands(),
		"permissions": []string{"clipboard.read", "clipboard.write", "storage", "notifications"},
	}
	for key, value := range extra {
		if value == nil {
			delete(manifest, key)
		} else {
			manifest[key] = value
		}
	}
	return manifest
}

func closeManager(t *testing.T, manager *Manager) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := manager.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestLifecyclePersistenceAndGracefulShutdown(t *testing.T) {
	env := newTestEnv(t)
	dir := env.install(env.user, "demo", simpleManifest(nil), nil)
	_ = dir
	manager := env.manager(nil)

	info, ok := manager.Get("demo")
	if !ok {
		t.Fatal("plugin demo not discovered")
	}
	if info.State != StateDisabled || info.Enabled || info.Name != "Test Plugin" || info.Version != "1.0.0" || info.Source != SourceUser {
		t.Fatalf("initial info = %+v", info)
	}
	if _, err := manager.RunCommand(context.Background(), "demo", "echo", nil); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("command before enable error = %v", err)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "demo", true), "enable")
	info = waitState(t, manager, "demo", StateRunning)
	if !info.Enabled || len(info.Permissions) != 4 || len(info.Commands) != len(testCommands()) {
		t.Fatalf("running info = %+v", info)
	}

	dataDir := filepath.Join(env.state, "demo")
	initParams := readInitParams(t, dataDir)
	if initParams.Plugin.ID != "demo" || initParams.Host.Version != "2.0.0" || initParams.Host.OS != runtime.GOOS || initParams.Host.Arch != runtime.GOARCH {
		t.Errorf("init params = %+v", initParams)
	}
	if initParams.Locale != "zh-CN" || initParams.Plugin.DataDir != dataDir || initParams.Plugin.Dir == "" {
		t.Errorf("init params context = %+v", initParams)
	}
	if len(initParams.Permissions) != 4 || len(initParams.Config) != 0 {
		t.Errorf("init params permissions/config = %v %v", initParams.Permissions, initParams.Config)
	}

	result := runCommand(t, manager, "demo", "echo", map[string]any{"value": "hello"})
	if result.Message != "hello" || result.Data["id"] != "demo" || result.Data["locale"] != "zh-CN" {
		t.Fatalf("echo result = %+v", result)
	}

	stateData, err := os.ReadFile(filepath.Join(env.config, "state.json"))
	requireNoError(t, err, "read state.json")
	var state stateDocument
	requireNoError(t, json.Unmarshal(stateData, &state), "decode state")
	if entry := state.Plugins["demo"]; !entry.Enabled || len(entry.GrantedPermissions) != 4 {
		t.Fatalf("persisted state = %+v", entry)
	}

	closeManager(t, manager)
	marker := filepath.Join(dataDir, "shutdown.marker")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("graceful shutdown marker missing: %v", err)
	}

	// A fresh manager restores the enabled plugin and starts it again.
	manager2 := env.manager(nil)
	waitState(t, manager2, "demo", StateRunning)
	// Shutdown marker is removed by the second init? It is not; remove it so a
	// later disable can prove a new graceful shutdown happened.
	_ = os.Remove(marker)
	requireNoError(t, manager2.SetEnabled(context.Background(), "demo", false), "disable")
	info = waitState(t, manager2, "demo", StateDisabled)
	if info.Enabled || info.Restarts != 0 {
		t.Fatalf("disabled info = %+v", info)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("disable did not shut down gracefully: %v", err)
	}
	if _, err := manager2.RunCommand(context.Background(), "demo", "echo", nil); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("command after disable error = %v", err)
	}
	closeManager(t, manager2)
}

func TestConfigDefaultsLiveUpdateValidationAndPersistence(t *testing.T) {
	env := newTestEnv(t)
	config := []any{
		map[string]any{"key": "greeting", "type": "string", "title": map[string]string{"zh-CN": "问候语", "en-US": "Greeting"}, "default": "hello", "required": true},
		map[string]any{"key": "retries", "type": "number", "title": "Retries", "default": 2, "min": 1, "max": 5},
		map[string]any{"key": "enabled", "type": "boolean", "title": "Enabled", "default": true},
		map[string]any{"key": "mode", "type": "select", "title": "Mode", "default": "a", "options": []any{
			map[string]any{"value": "a", "label": "A"}, map[string]any{"value": "b", "label": "B"},
		}},
	}
	env.install(env.user, "cfg", simpleManifest(map[string]any{"config": config}), nil)
	manager := env.manager(nil)

	info, _ := manager.Get("cfg")
	if len(info.Config) != 4 {
		t.Fatalf("config fields = %+v", info.Config)
	}
	if info.Config[0].Title != "问候语" || info.Config[0].Value != "hello" || info.Config[1].Value != float64(2) || info.Config[2].Value != true || info.Config[3].Value != "a" {
		t.Fatalf("resolved config field info = %+v", info.Config)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "cfg", true), "enable")
	waitState(t, manager, "cfg", StateRunning)

	initial := runCommand(t, manager, "cfg", "config", nil).Data["config"].(map[string]any)
	if initial["greeting"] != "hello" || initial["retries"] != float64(2) || initial["enabled"] != true || initial["mode"] != "a" {
		t.Fatalf("initial plugin config = %#v", initial)
	}

	requireNoError(t, manager.UpdateConfig(context.Background(), "cfg", map[string]any{"greeting": "hola", "retries": 4, "mode": "b"}), "update config")
	waitFor(t, 2*time.Second, "plugin to receive config.changed", func() bool {
		result, err := manager.RunCommand(context.Background(), "cfg", "config", nil)
		if err != nil {
			return false
		}
		cfg := result.Data["config"].(map[string]any)
		return cfg["greeting"] == "hola" && cfg["retries"] == float64(4) && cfg["mode"] == "b"
	})
	events := runCommand(t, manager, "cfg", "config-events", nil).Data["count"]
	if events != float64(1) {
		t.Errorf("config.changed events = %v, want 1", events)
	}
	remote := runCommand(t, manager, "cfg", "get-config-rpc", nil).Data["config"].(map[string]any)
	if remote["greeting"] != "hola" {
		t.Errorf("host.config.get = %#v", remote)
	}
	echo := runCommand(t, manager, "cfg", "echo", map[string]any{"value": "x"})
	if echo.Data["greeting"] != "hola" {
		t.Errorf("echo greeting = %v", echo.Data["greeting"])
	}

	for name, patch := range map[string]map[string]any{
		"range":   {"retries": 9},
		"unknown": {"nope": 1},
		"blank":   {"greeting": "   "},
		"type":    {"enabled": "yes"},
		"option":  {"mode": "z"},
	} {
		if err := manager.UpdateConfig(context.Background(), "cfg", patch); err == nil {
			t.Errorf("%s patch %v unexpectedly succeeded", name, patch)
		}
	}
	after := runCommand(t, manager, "cfg", "config", nil).Data["config"].(map[string]any)
	if after["greeting"] != "hola" || after["retries"] != float64(4) {
		t.Errorf("invalid patch mutated config: %#v", after)
	}
	info, _ = manager.Get("cfg")
	if info.Config[0].Value != "hola" || info.Config[1].Value != float64(4) {
		t.Errorf("info not refreshed after config update: %+v", info.Config)
	}

	closeManager(t, manager)
	manager2 := env.manager(nil)
	waitState(t, manager2, "cfg", StateRunning)
	initParams := readInitParams(t, filepath.Join(env.state, "cfg"))
	if initParams.Config["greeting"] != "hola" || initParams.Config["retries"] != float64(4) {
		t.Errorf("persisted config not passed on restart: %#v", initParams.Config)
	}
	closeManager(t, manager2)
}

func TestRequiredConfigBlocksEnableUntilProvided(t *testing.T) {
	env := newTestEnv(t)
	config := []any{
		map[string]any{"key": "token", "type": "password", "title": "Token", "required": true},
	}
	env.install(env.user, "needcfg", simpleManifest(map[string]any{"config": config, "permissions": []string{}}), nil)
	manager := env.manager(nil)
	err := manager.SetEnabled(context.Background(), "needcfg", true)
	requireErrorContains(t, err, "invalid configuration")
	requireErrorContains(t, err, "required")
	info, _ := manager.Get("needcfg")
	if info.Enabled || info.State != StateDisabled {
		t.Fatalf("plugin should stay disabled after rejected enable: %+v", info)
	}
	requireNoError(t, manager.UpdateConfig(context.Background(), "needcfg", map[string]any{"token": "secret"}), "update config")
	requireNoError(t, manager.SetEnabled(context.Background(), "needcfg", true), "enable after config")
	waitState(t, manager, "needcfg", StateRunning)
	initParams := readInitParams(t, filepath.Join(env.state, "needcfg"))
	if initParams.Config["token"] != "secret" {
		t.Errorf("token not passed to plugin: %#v", initParams.Config)
	}
}

func TestPermissionsAndNewPermissionApproval(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "limited", simpleManifest(map[string]any{"permissions": []string{"notifications"}}), nil)
	env.install(env.user, "full", simpleManifest(nil), nil)
	manager := env.manager(nil)

	requireNoError(t, manager.SetEnabled(context.Background(), "limited", true), "enable limited")
	waitState(t, manager, "limited", StateRunning)
	requireNoError(t, manager.SetEnabled(context.Background(), "full", true), "enable full")
	waitState(t, manager, "full", StateRunning)

	_, err := manager.RunCommand(context.Background(), "limited", "write", map[string]any{"text": "x"})
	requireErrorContains(t, err, "clipboard.write")
	if rpcErr := asRPCError(t, err); rpcErr.Code != pluginapi.CodePermissionDenied {
		t.Errorf("permission error code = %d", rpcErr.Code)
	}
	if env.host.writeCount() != 0 {
		t.Error("host clipboard write must not be called without permission")
	}
	_, err = manager.RunCommand(context.Background(), "limited", "storage-set", map[string]any{"key": "k", "value": "v"})
	if rpcErr := asRPCError(t, err); rpcErr.Code != pluginapi.CodePermissionDenied {
		t.Errorf("storage permission error = %v", err)
	}

	longTitle := strings.Repeat("标", maxNotifyTitleRunes+50)
	runCommand(t, manager, "limited", "notify", map[string]any{"kind": "weird", "title": longTitle, "message": "hello"})
	if env.host.noticeCount() != 1 {
		t.Fatalf("notices = %d, want 1", env.host.noticeCount())
	}
	notice := env.host.lastNotice()
	if notice.pluginID != "limited" || notice.notice.Kind != pluginapi.NoticeInfo || len([]rune(notice.notice.Title)) != maxNotifyTitleRunes || notice.notice.Message != "hello" {
		t.Errorf("notice = %+v", notice)
	}

	writeResult := runCommand(t, manager, "full", "write", map[string]any{"text": "hello clipboard"})
	if writeResult.Data["itemId"] != "item-1" || env.host.lastWrite().params.Text != "hello clipboard" || env.host.lastWrite().pluginID != "full" {
		t.Errorf("write result = %+v host=%+v", writeResult, env.host.lastWrite())
	}
	env.host.mu.Lock()
	env.host.writeErr = errors.New("pasteboard busy")
	env.host.mu.Unlock()
	_, err = manager.RunCommand(context.Background(), "full", "write", map[string]any{"text": "x"})
	requireErrorContains(t, err, "clipboard write failed: pasteboard busy")
	if rpcErr := asRPCError(t, err); rpcErr.Code != pluginapi.CodeUnavailable {
		t.Errorf("host error code = %d", rpcErr.Code)
	}
	env.host.mu.Lock()
	env.host.writeErr = nil
	env.host.mu.Unlock()

	event := pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindText, Text: "from outside", Origin: ""}
	manager.PublishClipboardChanged(event)
	waitFor(t, 2*time.Second, "full plugin to receive clipboard event", func() bool {
		result, err := manager.RunCommand(context.Background(), "full", "events", nil)
		if err != nil {
			return false
		}
		events, _ := result.Data["events"].([]any)
		return len(events) == 1
	})
	events := runCommand(t, manager, "full", "events", nil).Data["events"].([]any)
	if first := events[0].(map[string]any); first["text"] != "from outside" || first["kind"] != "text" {
		t.Errorf("clipboard event = %#v", first)
	}
	limitedEvents := runCommand(t, manager, "limited", "events", nil).Data["events"]
	if limitedEvents != nil && len(limitedEvents.([]any)) != 0 {
		t.Errorf("plugin without clipboard.read received events: %#v", limitedEvents)
	}

	// Rewrite the manifest with an extra permission. On the next start the
	// persisted grant no longer covers it and the plugin must not auto-start.
	env.writeManifest(filepath.Join(env.user, "full"), "full", map[string]any{
		"permissions": []string{"clipboard.read", "clipboard.write", "storage", "notifications", "network"},
	})
	closeManager(t, manager)

	manager2 := env.manager(nil)
	info := waitState(t, manager2, "full", StateFailed)
	if !info.Enabled || !strings.Contains(info.Error, "requires approval") || !strings.Contains(info.Error, "network") {
		t.Fatalf("approval state = %+v", info)
	}
	// Explicitly enabling again records the new permission set and starts it.
	requireNoError(t, manager2.SetEnabled(context.Background(), "full", true), "re-approve")
	waitState(t, manager2, "full", StateRunning)
	initParams := readInitParams(t, filepath.Join(env.state, "full"))
	foundNetwork := false
	for _, permission := range initParams.Permissions {
		if permission == "network" {
			foundNetwork = true
		}
	}
	if !foundNetwork {
		t.Errorf("network permission not granted after approval: %v", initParams.Permissions)
	}
	closeManager(t, manager2)
}

func TestHostStoragePersistsAcrossRestarts(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "kv", simpleManifest(nil), nil)
	manager := env.manager(nil)
	requireNoError(t, manager.SetEnabled(context.Background(), "kv", true), "enable")
	waitState(t, manager, "kv", StateRunning)

	runCommand(t, manager, "kv", "storage-set", map[string]any{"key": "alpha", "value": "one"})
	runCommand(t, manager, "kv", "storage-set", map[string]any{"key": "beta", "value": "two"})
	result := runCommand(t, manager, "kv", "storage-get", map[string]any{"key": "alpha"})
	if result.Data["found"] != true || !strings.Contains(result.Data["value"].(string), "one") {
		t.Fatalf("storage-get = %+v", result)
	}
	_, err := manager.RunCommand(context.Background(), "kv", "storage-get", map[string]any{"key": "bad key!"})
	if rpcErr := asRPCError(t, err); rpcErr.Code != pluginapi.CodeInvalidParams {
		t.Fatalf("invalid storage key error = %v", err)
	}
	runCommand(t, manager, "kv", "storage-delete", map[string]any{"key": "beta"})
	missing := runCommand(t, manager, "kv", "storage-get", map[string]any{"key": "beta"})
	if missing.Data["found"] != false {
		t.Fatalf("deleted key still found: %+v", missing)
	}
	closeManager(t, manager)

	manager2 := env.manager(nil)
	waitState(t, manager2, "kv", StateRunning)
	persisted := runCommand(t, manager2, "kv", "storage-get", map[string]any{"key": "alpha"})
	if persisted.Data["found"] != true || !strings.Contains(persisted.Data["value"].(string), "one") {
		t.Fatalf("storage not persisted: %+v", persisted)
	}
	closeManager(t, manager2)
}

func TestCrashRecoveryBackoffAndManualRestart(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "crashonce", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "crash_once"})
	crashDir := env.install(env.user, "crashloop", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "crash_always", "crashDelayMs": 10})
	manager := env.manager(func(opts *Options) {
		opts.MaxRestarts = 2
		opts.RestartBackoff = 20 * time.Millisecond
		opts.MaxRestartBackoff = 40 * time.Millisecond
	})

	requireNoError(t, manager.SetEnabled(context.Background(), "crashonce", true), "enable crashonce")
	waitFor(t, 5*time.Second, "crashonce to recover after one crash", func() bool {
		info, ok := manager.Get("crashonce")
		return ok && info.State == StateRunning && info.Restarts == 1
	})
	if result := runCommand(t, manager, "crashonce", "echo", map[string]any{"value": "alive"}); result.Message != "alive" {
		t.Errorf("echo after recovery = %+v", result)
	}

	requireNoError(t, manager.SetEnabled(context.Background(), "crashloop", true), "enable crashloop")
	info := waitState(t, manager, "crashloop", StateFailed)
	if info.Restarts != 3 || !strings.Contains(info.Error, "exited unexpectedly") {
		t.Fatalf("failed info = %+v", info)
	}
	// Fix the plugin on disk and retry explicitly.
	env.setBehavior(crashDir, nil)
	requireNoError(t, manager.Restart(context.Background(), "crashloop"), "restart crashloop")
	info = waitState(t, manager, "crashloop", StateRunning)
	if info.Restarts != 0 || info.Error != "" {
		t.Fatalf("restarted info = %+v", info)
	}
	if result := runCommand(t, manager, "crashloop", "echo", map[string]any{"value": "ok"}); result.Message != "ok" {
		t.Errorf("echo after manual restart = %+v", result)
	}
}

func TestInitFailuresBackoffTimeoutAndProtocolMismatch(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "hang", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "hang_init"})
	env.install(env.user, "badproto", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "raw_bad_protocol"})
	env.install(env.user, "initerr", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "init_error"})
	manager := env.manager(func(opts *Options) {
		opts.InitializeTimeout = 150 * time.Millisecond
		opts.MaxRestarts = 1
		opts.RestartBackoff = 10 * time.Millisecond
		opts.MaxRestartBackoff = 10 * time.Millisecond
	})
	start := time.Now()
	for id, want := range map[string]string{
		"hang":     "initialize plugin",
		"badproto": "incompatible protocol version",
		"initerr":  "init exploded",
	} {
		requireNoError(t, manager.SetEnabled(context.Background(), id, true), "enable "+id)
		info := waitState(t, manager, id, StateFailed)
		if !strings.Contains(info.Error, want) || info.Restarts != 2 {
			t.Errorf("%s failed info = %+v (want error containing %q)", id, info, want)
		}
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("init failure handling took too long: %s", time.Since(start))
	}
}

func TestStallShutdownIsForceKilled(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "stall", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "stall_shutdown"})
	manager := env.manager(func(opts *Options) {
		opts.ShutdownTimeout = 120 * time.Millisecond
	})
	requireNoError(t, manager.SetEnabled(context.Background(), "stall", true), "enable")
	waitState(t, manager, "stall", StateRunning)
	start := time.Now()
	closeManager(t, manager)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("force shutdown took %s, expected < 2s", elapsed)
	}
}

func TestCommandValidationPluginErrorsAndCrashDuringCommand(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "cmd", simpleManifest(map[string]any{"permissions": []string{}}), nil)
	manager := env.manager(nil)
	if _, err := manager.RunCommand(context.Background(), "missing", "echo", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing plugin error = %v", err)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "cmd", true), "enable")
	waitState(t, manager, "cmd", StateRunning)

	if _, err := manager.RunCommand(context.Background(), "cmd", "nope", nil); err == nil || !strings.Contains(err.Error(), "no command") {
		t.Errorf("unknown command error = %v", err)
	}
	if _, err := manager.RunCommand(context.Background(), "cmd", "echo", map[string]any{"value": 12}); err == nil || !strings.Contains(err.Error(), "must be a string") {
		t.Errorf("invalid input type error = %v", err)
	}
	if _, err := manager.RunCommand(context.Background(), "cmd", "echo", map[string]any{"bad": "x"}); err == nil || !strings.Contains(err.Error(), "unknown input") {
		t.Errorf("unknown input error = %v", err)
	}
	if _, err := manager.RunCommand(context.Background(), "cmd", "write", nil); err == nil || !strings.Contains(err.Error(), "required") {
		t.Errorf("missing required input error = %v", err)
	}
	_, err := manager.RunCommand(context.Background(), "cmd", "panic", nil)
	if rpcErr := asRPCError(t, err); rpcErr.Code != pluginapi.CodeInternalError {
		t.Errorf("panic error = %v", err)
	}
	_, err = manager.RunCommand(context.Background(), "cmd", "fail", nil)
	if rpcErr := asRPCError(t, err); rpcErr.Code != pluginapi.CodeInvalidParams || rpcErr.Message != "command failed deliberately" {
		t.Errorf("plugin error = %v", err)
	}
	// The server must still work after a recovered panic.
	if result := runCommand(t, manager, "cmd", "echo", map[string]any{"value": "still here"}); result.Message != "still here" {
		t.Errorf("echo after panic = %+v", result)
	}
	// A plugin that exits during a command is restarted by the supervisor.
	if _, err := manager.RunCommand(context.Background(), "cmd", "crash", nil); err == nil {
		t.Error("crash command should fail the RPC")
	}
	waitFor(t, 5*time.Second, "plugin to restart after crash during command", func() bool {
		info, ok := manager.Get("cmd")
		return ok && info.State == StateRunning && info.Restarts >= 1
	})
	if result := runCommand(t, manager, "cmd", "echo", map[string]any{"value": "back"}); result.Message != "back" {
		t.Errorf("echo after crash restart = %+v", result)
	}
}

func TestInvalidManifestsDuplicatesAndMissingEntry(t *testing.T) {
	env := newTestEnv(t)
	// Invalid manifest: parsed JSON but fails validation.
	env.install(env.user, "broken", map[string]any{"id": "Bad ID", "commands": nil, "permissions": nil}, nil)
	// Duplicate ID: bundled wins over user root.
	env.install(env.bundled, "dup", map[string]any{"id": "acme.dup", "name": "Bundled", "commands": testCommands()}, nil)
	env.install(env.user, "dup2", map[string]any{"id": "acme.dup", "name": "User copy", "commands": testCommands()}, nil)
	// Valid manifest but no entry for this platform.
	env.install(env.user, "wrongplat", map[string]any{"entry": map[string]string{"plan9/amd64": "plugin-bin"}, "commands": nil, "permissions": nil}, nil)
	// Valid manifest pointing at a missing executable.
	missingDir := env.install(env.user, "missingbin", map[string]any{"commands": nil, "permissions": nil}, nil)
	env.writeManifest(missingDir, "missingbin", map[string]any{"entry": "bin/not-there"})
	// Completely broken JSON.
	corruptDir := filepath.Join(env.user, "corrupt")
	requireNoError(t, os.MkdirAll(corruptDir, 0o755), "mkdir corrupt")
	requireNoError(t, os.WriteFile(filepath.Join(corruptDir, ManifestFileName), []byte("{not json"), 0o644), "write corrupt manifest")

	manager := env.manager(nil)
	list := manager.List()
	byID := map[string]Info{}
	for _, info := range list {
		byID[info.ID] = info
	}
	if len(list) != 5 {
		t.Fatalf("List length = %d, want 5: %+v", len(list), list)
	}
	if info := byID["broken"]; info.State != StateInvalid || !strings.Contains(info.Error, "invalid plugin id") {
		t.Errorf("broken = %+v", info)
	}
	if info := byID["acme.dup"]; info.State != StateDisabled || info.Name != "Bundled" || info.Source != SourceBundled {
		t.Errorf("duplicate winner = %+v", info)
	}
	if _, exists := byID["User copy"]; exists {
		t.Error("duplicate user plugin should have been skipped")
	}
	if info := byID["wrongplat"]; info.State != StateInvalid || !strings.Contains(info.Error, "no executable declared") {
		t.Errorf("wrongplat = %+v", info)
	}
	if info := byID["missingbin"]; info.State != StateInvalid || !strings.Contains(info.Error, "executable") {
		t.Errorf("missingbin = %+v", info)
	}
	if info := byID["corrupt"]; info.State != StateInvalid || !strings.Contains(info.Error, "parse manifest") {
		t.Errorf("corrupt = %+v", info)
	}
	// Invalid entries cannot be enabled.
	if err := manager.SetEnabled(context.Background(), "broken", true); err == nil {
		t.Error("enabling invalid plugin should fail")
	}
	// List is sorted by ID.
	for i := 1; i < len(list); i++ {
		if list[i-1].ID > list[i].ID {
			t.Errorf("List not sorted: %s > %s", list[i-1].ID, list[i].ID)
		}
	}
}

func TestCapabilityProviderAndCall(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "z-ocr", simpleManifest(map[string]any{"capabilities": []string{"ocr"}, "permissions": []string{}}), nil)
	env.install(env.user, "a-ocr", simpleManifest(map[string]any{"capabilities": []string{"ocr"}, "permissions": []string{}}), nil)
	env.install(env.user, "plain", simpleManifest(map[string]any{"permissions": []string{}}), nil)
	manager := env.manager(nil)

	if manager.HasCapability(pluginapi.CapabilityOCR) {
		t.Fatal("capability available before enabling any plugin")
	}
	var result pluginapi.OCRRecognizeResult
	if _, err := manager.CallCapability(context.Background(), pluginapi.CapabilityOCR, pluginapi.MethodOCRRecognize, pluginapi.OCRRecognizeParams{ImagePath: "/tmp/a.png"}, &result); !errors.Is(err, ErrNoProvider) {
		t.Fatalf("no provider error = %v", err)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "z-ocr", true), "enable z-ocr")
	requireNoError(t, manager.SetEnabled(context.Background(), "plain", true), "enable plain")
	waitState(t, manager, "z-ocr", StateRunning)
	waitState(t, manager, "plain", StateRunning)
	if id, ok := manager.ProviderID(pluginapi.CapabilityOCR); !ok || id != "z-ocr" {
		t.Fatalf("provider = %q %v", id, ok)
	}
	providerID, err := manager.CallCapability(context.Background(), pluginapi.CapabilityOCR, pluginapi.MethodOCRRecognize, pluginapi.OCRRecognizeParams{ImagePath: "/tmp/a.png"}, &result)
	requireNoError(t, err, "CallCapability")
	if providerID != "z-ocr" || result.Text != "ocr:/tmp/a.png" || result.Provider != "test-plugin" {
		t.Fatalf("capability result = %q %+v", providerID, result)
	}
	// a-ocr sorts first once enabled.
	requireNoError(t, manager.SetEnabled(context.Background(), "a-ocr", true), "enable a-ocr")
	waitState(t, manager, "a-ocr", StateRunning)
	if id, _ := manager.ProviderID(pluginapi.CapabilityOCR); id != "a-ocr" {
		t.Errorf("provider after second plugin = %q, want a-ocr", id)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "a-ocr", false), "disable a-ocr")
	requireNoError(t, manager.SetEnabled(context.Background(), "z-ocr", false), "disable z-ocr")
	if manager.HasCapability(pluginapi.CapabilityOCR) {
		t.Error("capability still available after disabling providers")
	}
}

func TestConcurrentOperationsAreRaceFree(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "conc", simpleManifest(nil), nil)
	manager := env.manager(nil)
	requireNoError(t, manager.SetEnabled(context.Background(), "conc", true), "enable")
	waitState(t, manager, "conc", StateRunning)

	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		worker := worker
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				switch worker % 3 {
				case 0:
					_ = manager.List()
					_, _ = manager.Get("conc")
					manager.PublishClipboardChanged(pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindText, Text: "event"})
				case 1:
					_ = manager.UpdateConfig(context.Background(), "conc", map[string]any{})
					_, _ = manager.RunCommand(context.Background(), "conc", "echo", map[string]any{"value": "x"})
				default:
					_, _ = manager.Get("conc")
					_ = manager.HasCapability("ocr")
				}
			}
		}()
	}
	wg.Wait()
	info, _ := manager.Get("conc")
	if info.State != StateRunning {
		t.Fatalf("plugin left running state under concurrency: %+v", info)
	}
	closeManager(t, manager)
}

func TestDisableWithCanceledContextSettlesToDisabled(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "stall", simpleManifest(map[string]any{"permissions": []string{}}), map[string]any{"mode": "stall_shutdown"})
	manager := env.manager(func(opts *Options) {
		opts.ShutdownTimeout = 100 * time.Millisecond
	})
	requireNoError(t, manager.SetEnabled(context.Background(), "stall", true), "enable")
	waitState(t, manager, "stall", StateRunning)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := manager.SetEnabled(ctx, "stall", false); !errors.Is(err, context.Canceled) {
		t.Fatalf("disable error = %v, want context canceled", err)
	}
	info := waitState(t, manager, "stall", StateDisabled)
	if info.Enabled || info.Error != "" {
		t.Fatalf("disabled info = %+v", info)
	}
}
