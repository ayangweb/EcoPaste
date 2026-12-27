package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependenciesAutoEnableAndDisableGuard(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "base", simpleManifest(map[string]any{"version": "1.0.0", "permissions": []string{}}), nil)
	env.install(env.user, "dep", simpleManifest(map[string]any{
		"dependencies": map[string]string{"base": ">=1.0.0 <2.0.0"},
		"permissions":  []string{},
	}), nil)
	env.install(env.user, "needs-missing", simpleManifest(map[string]any{
		"dependencies": map[string]string{"ghost": ">=1.0.0"},
		"permissions":  []string{},
	}), nil)
	env.install(env.user, "needs-newer", simpleManifest(map[string]any{
		"dependencies": map[string]string{"base": ">=2.0.0"},
		"permissions":  []string{},
	}), nil)
	env.install(env.user, "cyc-a", simpleManifest(map[string]any{
		"dependencies": map[string]string{"cyc-b": "*"}, "permissions": []string{},
	}), nil)
	env.install(env.user, "cyc-b", simpleManifest(map[string]any{
		"dependencies": map[string]string{"cyc-a": "*"}, "permissions": []string{},
	}), nil)
	env.install(env.user, "badbase", map[string]any{"id": "badbase", "name": "Bad", "version": "nope", "apiVersion": "1", "entry": "plugin-bin", "permissions": nil, "commands": nil}, nil)
	env.install(env.user, "needs-bad", simpleManifest(map[string]any{
		"dependencies": map[string]string{"badbase": "*"}, "permissions": []string{},
	}), nil)

	manager := env.manager(nil)
	requireErrorContains(t, manager.SetEnabled(context.Background(), "needs-missing", true), "missing dependency")
	requireErrorContains(t, manager.SetEnabled(context.Background(), "needs-newer", true), "requires base >=2.0.0, installed 1.0.0")
	requireErrorContains(t, manager.SetEnabled(context.Background(), "cyc-a", true), "dependency cycle")
	requireErrorContains(t, manager.SetEnabled(context.Background(), "needs-bad", true), `dependency "badbase" is invalid`)

	requireNoError(t, manager.SetEnabled(context.Background(), "dep", true), "enable dep")
	waitState(t, manager, "dep", StateRunning)
	waitState(t, manager, "base", StateRunning)
	baseInfo, _ := manager.Get("base")
	depInfo, _ := manager.Get("dep")
	if !baseInfo.Enabled || !depInfo.Enabled {
		t.Fatalf("dependency should be auto-enabled: base=%+v dep=%+v", baseInfo, depInfo)
	}
	var state stateDocument
	stateData, err := os.ReadFile(filepath.Join(env.config, "state.json"))
	requireNoError(t, err, "read state")
	requireNoError(t, json.Unmarshal(stateData, &state), "decode state")
	if !state.Plugins["base"].Enabled || !state.Plugins["dep"].Enabled {
		t.Fatalf("persisted state = %+v", state.Plugins)
	}

	err = manager.SetEnabled(context.Background(), "base", false)
	requireErrorContains(t, err, "required by dep")
	if info, _ := manager.Get("base"); info.State != StateRunning || !info.Enabled {
		t.Fatalf("base should keep running after refused disable: %+v", info)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "dep", false), "disable dep")
	waitState(t, manager, "dep", StateDisabled)
	requireNoError(t, manager.SetEnabled(context.Background(), "base", false), "disable base")
	waitState(t, manager, "base", StateDisabled)
}

func TestConflictsAreSymmetricAndVersionAware(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "base", simpleManifest(map[string]any{"version": "1.0.0", "permissions": []string{}}), nil)
	env.install(env.user, "oldblocker", simpleManifest(map[string]any{
		"conflicts": map[string]string{"base": ">=1.0.0"}, "permissions": []string{},
	}), nil)
	env.install(env.user, "oldonly", simpleManifest(map[string]any{
		"conflicts": map[string]string{"base": "<1.0.0"}, "permissions": []string{},
	}), nil)
	env.install(env.user, "selfdep", simpleManifest(map[string]any{
		"dependencies": map[string]string{"base": "*"},
		"conflicts":    map[string]string{"base": ">=1.0.0"},
		"permissions":  []string{},
	}), nil)
	manager := env.manager(nil)

	requireNoError(t, manager.SetEnabled(context.Background(), "base", true), "enable base")
	waitState(t, manager, "base", StateRunning)
	requireErrorContains(t, manager.SetEnabled(context.Background(), "oldblocker", true), "conflicts with base 1.0.0")
	requireErrorContains(t, manager.SetEnabled(context.Background(), "selfdep", true), "conflicts with base 1.0.0")
	// Conflict constraint that does not match the installed version is fine.
	requireNoError(t, manager.SetEnabled(context.Background(), "oldonly", true), "enable oldonly")
	waitState(t, manager, "oldonly", StateRunning)

	requireNoError(t, manager.SetEnabled(context.Background(), "base", false), "disable base")
	requireNoError(t, manager.SetEnabled(context.Background(), "oldblocker", true), "enable oldblocker")
	waitState(t, manager, "oldblocker", StateRunning)
	// Enabling base now is blocked by the already-enabled blocker's declaration.
	requireErrorContains(t, manager.SetEnabled(context.Background(), "base", true), "oldblocker conflicts with base 1.0.0")
	if info, _ := manager.Get("base"); info.Enabled || info.State != StateDisabled {
		t.Fatalf("base should stay disabled: %+v", info)
	}
}

func TestPersistedEnabledPluginWithDisabledDependencyFailsUntilFixed(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "base", simpleManifest(map[string]any{"permissions": []string{}}), nil)
	env.install(env.user, "dep", simpleManifest(map[string]any{
		"dependencies": map[string]string{"base": ">=1.0.0"}, "permissions": []string{},
	}), nil)
	requireNoError(t, os.MkdirAll(env.config, 0o700), "mkdir config")
	state := stateDocument{Version: 1, Plugins: map[string]pluginStateEntry{
		"dep":  {Enabled: true},
		"base": {Enabled: false},
	}}
	data, _ := json.Marshal(state)
	requireNoError(t, os.WriteFile(filepath.Join(env.config, "state.json"), data, 0o600), "write state")

	manager := env.manager(nil)
	info := waitState(t, manager, "dep", StateFailed)
	if !strings.Contains(info.Error, `dependency "base" is disabled`) {
		t.Fatalf("dep failed info = %+v", info)
	}
	if base, _ := manager.Get("base"); base.State != StateDisabled || base.Enabled {
		t.Fatalf("base should stay disabled: %+v", base)
	}
	requireNoError(t, manager.SetEnabled(context.Background(), "base", true), "enable base")
	waitState(t, manager, "base", StateRunning)
	requireNoError(t, manager.Restart(context.Background(), "dep"), "restart dep")
	waitState(t, manager, "dep", StateRunning)
}

func TestDependencyPermissionsAreGrantedWhenAutoEnabled(t *testing.T) {
	env := newTestEnv(t)
	env.install(env.user, "base", simpleManifest(map[string]any{"permissions": []string{"notifications"}}), nil)
	env.install(env.user, "dep", simpleManifest(map[string]any{
		"dependencies": map[string]string{"base": "*"}, "permissions": []string{},
	}), nil)
	manager := env.manager(nil)
	requireNoError(t, manager.SetEnabled(context.Background(), "dep", true), "enable dep")
	waitState(t, manager, "dep", StateRunning)
	waitState(t, manager, "base", StateRunning)
	runCommand(t, manager, "base", "notify", map[string]any{"title": "from dependency"})
	if env.host.noticeCount() != 1 {
		t.Fatalf("base notifications = %d", env.host.noticeCount())
	}

	// If the dependency manifest later gains a permission, enabling another
	// plugin must not silently grant it: the dependency needs explicit approval.
	env.writeManifest(filepath.Join(env.user, "base"), "base", map[string]any{
		"permissions": []string{"notifications", "network"},
	})
	env.install(env.user, "other", simpleManifest(map[string]any{
		"dependencies": map[string]string{"base": "*"}, "permissions": []string{},
	}), nil)
	closeManager(t, manager)

	manager2 := env.manager(nil)
	waitState(t, manager2, "base", StateFailed)
	// Enabling "other" must not silently grant base's new permission.
	requireErrorContains(t, manager2.SetEnabled(context.Background(), "other", true), "needs approval")
	requireNoError(t, manager2.SetEnabled(context.Background(), "base", true), "explicit approval for base")
	waitState(t, manager2, "base", StateRunning)
	requireNoError(t, manager2.SetEnabled(context.Background(), "other", true), "enable other after approval")
	waitState(t, manager2, "other", StateRunning)
}
