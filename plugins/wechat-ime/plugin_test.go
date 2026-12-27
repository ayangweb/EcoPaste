package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	wxime "github.com/mkdir700/wx-ime-sdk/go"
)

func TestParseConfigDefaultsAndOverrides(t *testing.T) {
	cfg := parseConfig(nil)
	if cfg.DeviceName != "EcoPaste" || !cfg.SyncEnabled || !cfg.SyncImages || cfg.PollInterval != 4*time.Second {
		t.Fatalf("defaults = %+v", cfg)
	}
	cfg = parseConfig(map[string]any{
		"deviceName":      "  My Mac ",
		"syncEnabled":     false,
		"syncImages":      false,
		"pollIntervalSec": float64(1),
	})
	if cfg.DeviceName != "My Mac" || cfg.SyncEnabled || cfg.SyncImages || cfg.PollInterval != 2*time.Second {
		t.Fatalf("clamped = %+v", cfg)
	}
	cfg = parseConfig(map[string]any{"pollIntervalSec": float64(999), "deviceName": "   ", "syncEnabled": "yes"})
	if cfg.PollInterval != 60*time.Second || cfg.DeviceName != "EcoPaste" || !cfg.SyncEnabled {
		t.Fatalf("max/fallback = %+v", cfg)
	}
}

func TestFriendlyErrorMappings(t *testing.T) {
	cases := map[error]string{
		wxime.ErrNotPaired:                "尚未完成配对",
		wxime.ErrOutcomeUnknown:           "不会自动重试",
		wxime.ErrPairingInUse:             "已有配对",
		wxime.ErrIdentityInUse:            "其他进程占用",
		wxime.ErrClosed:                   "已关闭",
		context.DeadlineExceeded:          "超时",
		context.Canceled:                  "已取消",
		&wxime.BusinessError{Status: 403}: "状态 403",
	}
	for input, want := range cases {
		if got := friendlyError(input); !strings.Contains(got, want) {
			t.Errorf("friendlyError(%v) = %q, want substring %q", input, got, want)
		}
	}
	if got := friendlyError(nil); got != "" {
		t.Errorf("friendlyError(nil) = %q", got)
	}
}

func TestOnClipboardChangedFiltersOriginsAndKinds(t *testing.T) {
	plugin := newWeChatPlugin()
	plugin.onClipboardChanged(pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindText, Text: "echo", Origin: pluginapi.PluginOrigin(pluginID)})
	plugin.onClipboardChanged(pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindFiles, Files: []string{"/tmp/a"}})
	plugin.onClipboardChanged(pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindImage})
	select {
	case event := <-plugin.sendCh:
		t.Fatalf("unexpected queued event: %+v", event)
	default:
	}
	plugin.onClipboardChanged(pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindText, Text: "first"})
	plugin.onClipboardChanged(pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindText, Text: "second"})
	if event := <-plugin.sendCh; event.Text != "second" {
		t.Fatalf("coalesced event = %+v, want newest", event)
	}
}

func TestPairRejectsInvalidAndConflictingState(t *testing.T) {
	plugin := newWeChatPlugin()
	if _, err := plugin.commandPair("12345"); err == nil {
		t.Fatal("short code should be rejected")
	}
	if _, err := plugin.commandPair("12a456"); err == nil {
		t.Fatal("non-digit code should be rejected")
	}
	if _, err := plugin.commandPair("012345"); err == nil || !strings.Contains(err.Error(), "初始化") {
		t.Fatalf("uninitialized pair error = %v", err)
	}
	plugin.mu.Lock()
	plugin.ctx = context.Background()
	plugin.paired = true
	plugin.mu.Unlock()
	if _, err := plugin.commandPair("012345"); err == nil || !strings.Contains(err.Error(), "已配对") {
		t.Fatalf("paired error = %v", err)
	}
}

func TestStatusDataReflectsState(t *testing.T) {
	plugin := newWeChatPlugin()
	plugin.mu.Lock()
	plugin.paired = true
	plugin.pairing = "paired"
	plugin.devices = []wxime.Device{{Uin: 42, Name: "Phone", Platform: 2}}
	plugin.local = &wxime.LocalDevice{Uin: 7, Name: "EcoPaste"}
	plugin.cfg = parseConfig(map[string]any{"syncEnabled": false, "pollIntervalSec": float64(9)})
	plugin.mu.Unlock()
	data := plugin.statusData()
	if data["paired"] != true || data["pairing"] != "paired" || data["syncEnabled"] != false || data["pollInterval"] != 9 {
		t.Fatalf("status = %+v", data)
	}
	devices := data["devices"].([]wxime.Device)
	if len(devices) != 1 || devices[0].Name != "Phone" {
		t.Fatalf("devices = %+v", devices)
	}
	if _, err := json.Marshal(data); err != nil {
		t.Fatalf("status should be JSON-serializable: %v", err)
	}
}

func validManifestEntry(entry any) bool {
	switch value := entry.(type) {
	case string:
		return value != ""
	case map[string]any:
		if len(value) == 0 {
			return false
		}
		for platform, target := range value {
			if platform == "" || target == "" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func TestManifestDeclaresPluginContract(t *testing.T) {
	data, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		ID          string            `json:"id"`
		Version     string            `json:"version"`
		APIVersion  string            `json:"apiVersion"`
		Entry       any               `json:"entry"`
		Permissions []string          `json:"permissions"`
		Config      []json.RawMessage `json:"config"`
		Commands    []struct {
			ID string `json:"id"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("manifest json: %v", err)
	}
	if manifest.ID != pluginID || manifest.Version != pluginVersion || manifest.APIVersion != pluginapi.ProtocolVersion || !validManifestEntry(manifest.Entry) {
		t.Fatalf("manifest identity = %+v", manifest)
	}
	entry, ok := manifest.Entry.(map[string]any)
	if !ok {
		t.Fatalf("manifest entry = %#v, want platform map", manifest.Entry)
	}
	for _, platform := range []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"} {
		target, ok := entry[platform].(string)
		if !ok || target == "" {
			t.Errorf("manifest missing entry for %s", platform)
		} else if strings.HasPrefix(platform, "windows/") && !strings.HasSuffix(target, ".exe") {
			t.Errorf("manifest entry for %s = %q, want .exe", platform, target)
		}
	}
	required := map[string]bool{
		pluginapi.PermissionClipboardRead: true, pluginapi.PermissionClipboardWrite: true,
		pluginapi.PermissionStorage: true, pluginapi.PermissionNotifications: true, pluginapi.PermissionNetwork: true,
	}
	for _, permission := range manifest.Permissions {
		delete(required, permission)
	}
	if len(required) != 0 {
		t.Fatalf("manifest missing permissions: %v", required)
	}
	commands := map[string]bool{}
	for _, command := range manifest.Commands {
		commands[command.ID] = true
	}
	for _, want := range []string{"status", "pair", "cancel-pairing", "send"} {
		if !commands[want] {
			t.Errorf("manifest missing command %q", want)
		}
	}
	if len(manifest.Config) == 0 {
		t.Error("manifest declares no config fields")
	}
}

type fakeAckClient struct {
	err   error
	calls int
	last  wxime.ReceivedID
}

func (f *fakeAckClient) Acknowledge(_ context.Context, id wxime.ReceivedID) error {
	f.calls++
	f.last = id
	return f.err
}

func TestPendingAcknowledgementRetriesWithoutDeliveringAgain(t *testing.T) {
	p := newWeChatPlugin()
	p.received = 3
	receipt := &wxime.ReceivedClipboard{ID: wxime.ReceivedID{Group: 1, Version: 2}}
	pending := &pendingDelivery{item: receipt, delivered: true}
	client := &fakeAckClient{err: errors.New("service unavailable")}

	remaining, ok := p.processPending(context.Background(), client, pending, time.Millisecond)
	if !ok || remaining != pending || client.calls != 1 {
		t.Fatalf("retry state = (%v, %v), calls = %d", remaining, ok, client.calls)
	}
	if !pending.delivered {
		t.Fatal("delivered flag cleared on ack failure")
	}
	p.mu.Lock()
	gotErr := p.lastError
	received := p.received
	p.mu.Unlock()
	if !strings.Contains(gotErr, "确认同步消息失败") || received != 3 {
		t.Fatalf("after ack failure: error=%q received=%d", gotErr, received)
	}

	client.err = nil
	remaining, ok = p.processPending(context.Background(), client, remaining, time.Millisecond)
	if !ok || remaining != nil || client.calls != 2 || client.last != receipt.ID {
		t.Fatalf("after ack retry: remaining=%v ok=%v calls=%d last=%+v", remaining, ok, client.calls, client.last)
	}
	p.mu.Lock()
	gotErr = p.lastError
	received = p.received
	p.mu.Unlock()
	if gotErr != "" || received != 3 {
		t.Fatalf("after ack success: error=%q received=%d", gotErr, received)
	}
}

func TestSendCommandRequiresPairing(t *testing.T) {
	p := newWeChatPlugin()
	_, err := p.command(context.Background(), "send", map[string]any{"text": "hello"})
	if err == nil || !strings.Contains(err.Error(), "配对") {
		t.Fatalf("send error = %v", err)
	}
	select {
	case event := <-p.sendCh:
		t.Fatalf("queued unpaired send: %+v", event)
	default:
	}
}

func TestShutdownWaitsForPairWorker(t *testing.T) {
	p := newWeChatPlugin()
	p.ctx, p.cancel = context.WithCancel(context.Background())
	p.runWG.Add(1)
	go func() {
		<-p.ctx.Done()
		p.runWG.Done()
	}()
	p.pairDone = make(chan struct{})

	done := make(chan error, 1)
	go func() { done <- p.shutdown(context.Background()) }()
	select {
	case err := <-done:
		t.Fatalf("shutdown returned before pair worker finished: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(p.pairDone)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish after pair worker closed")
	}
}
