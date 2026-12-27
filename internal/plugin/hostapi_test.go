package plugin

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func TestHostAPIRejectsRequestsBeforeInitialize(t *testing.T) {
	manager := NewManager(Options{})
	inst := &instance{
		entry:       &entry{id: "demo", kv: map[string]json.RawMessage{}},
		permissions: map[string]bool{pluginapi.PermissionStorage: true},
	}
	_, err := manager.handleHostRequest(inst, pluginapi.MethodStorageGet, json.RawMessage(`{"key":"a"}`))
	var rpcErr *pluginapi.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != pluginapi.CodeUnavailable {
		t.Fatalf("request before initialize error = %v, want CodeUnavailable", err)
	}
	inst.initialized.Store(true)
	if _, err := manager.handleHostRequest(inst, pluginapi.MethodStorageGet, json.RawMessage(`{"key":"a"}`)); err != nil {
		t.Fatalf("request after initialize: %v", err)
	}
}

func TestHostConfigGetUsesInstanceEntry(t *testing.T) {
	manager := NewManager(Options{})
	instEntry := &entry{id: "demo", configValues: map[string]any{"value": "from-instance"}}
	manager.entries["demo"] = &entry{id: "demo", configValues: map[string]any{"value": "stale"}}
	inst := &instance{entry: instEntry}
	params, ok := manager.handleConfigGet(inst).(pluginapi.ConfigParams)
	if !ok || params.Config["value"] != "from-instance" {
		t.Fatalf("config = %#v", params)
	}
}
