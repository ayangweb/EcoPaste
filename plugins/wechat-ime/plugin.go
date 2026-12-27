package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	wxime "github.com/mkdir700/wx-ime-sdk/go"
)

const (
	pluginID = "wechat-ime"

	networkTimeout     = 20 * time.Second
	groupTimeout       = 10 * time.Second
	clipboardTimeout   = 10 * time.Second
	sendTimeout        = 20 * time.Second
	pairingWaitTimeout = 2 * time.Minute
	reconnectBackoff   = time.Minute
	noticeRepeatWindow = time.Minute
)

type wechatPlugin struct {
	server *pluginapi.Server

	mu       sync.Mutex
	dataDir  string
	cfg      pluginConfig
	ctx      context.Context
	cancel   context.CancelFunc
	started  bool
	client   *wxime.Client
	clientMu sync.Mutex

	paired       bool
	pairing      string // idle | starting | waiting | failed | paired
	pairingError string
	pairCancel   context.CancelFunc
	pairDone     chan struct{}
	devices      []wxime.Device
	local        *wxime.LocalDevice

	sent           int
	received       int
	lastSentAt     string
	lastReceivedAt string
	lastSentDigest string
	lastError      string
	lastErrorAt    string

	notices map[string]time.Time
	wakeCh  chan struct{}
	sendCh  chan pluginapi.ClipboardChangedParams
	runWG   sync.WaitGroup
}

func newWeChatPlugin() *wechatPlugin {
	return &wechatPlugin{
		cfg:     defaultConfig(),
		pairing: "idle",
		notices: map[string]time.Time{},
		wakeCh:  make(chan struct{}, 1),
		sendCh:  make(chan pluginapi.ClipboardChangedParams, 1),
	}
}

func (p *wechatPlugin) initialize(_ context.Context, params pluginapi.InitializeParams) (pluginapi.InitializeResult, error) {
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return pluginapi.InitializeResult{}, pluginapi.NewError(pluginapi.CodeInvalidRequest, "plugin is already initialized")
	}
	p.started = true
	p.dataDir = params.Plugin.DataDir
	p.cfg = parseConfig(params.Config)
	if p.dataDir == "" {
		p.dataDir = filepath.Join(os.TempDir(), "ecopaste-wechat-ime")
	}
	if err := os.MkdirAll(p.dataDir, 0o700); err != nil {
		p.mu.Unlock()
		return pluginapi.InitializeResult{}, pluginapi.Errorf(pluginapi.CodeInternalError, "create plugin data directory: %v", err)
	}
	p.ctx, p.cancel = context.WithCancel(context.Background())
	ctx := p.ctx
	p.mu.Unlock()

	p.runWG.Add(1)
	go p.run(ctx)
	return pluginapi.InitializeResult{Name: pluginName, Version: pluginVersion}, nil
}

func (p *wechatPlugin) shutdown(ctx context.Context) error {
	p.mu.Lock()
	cancel := p.cancel
	pairDone := p.pairDone
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		p.runWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	if pairDone != nil {
		select {
		case <-pairDone:
		case <-ctx.Done():
		}
	}
	p.closeClient()
	return nil
}

func (p *wechatPlugin) closeClient() {
	p.clientMu.Lock()
	client := p.client
	p.client = nil
	p.clientMu.Unlock()
	if client != nil {
		_ = client.Close()
	}
}

func (p *wechatPlugin) ensureClient(ctx context.Context, deviceName string) (*wxime.Client, error) {
	p.clientMu.Lock()
	defer p.clientMu.Unlock()
	if p.client != nil {
		return p.client, nil
	}
	if strings.TrimSpace(deviceName) == "" {
		deviceName = defaultDeviceName
	}
	openCtx, cancel := context.WithTimeout(ctx, networkTimeout)
	defer cancel()
	p.mu.Lock()
	stateDir := filepath.Join(p.dataDir, "wetype")
	p.mu.Unlock()
	client, err := wxime.Open(openCtx, wxime.ClientOptions{StateDir: stateDir, DeviceName: deviceName})
	if err != nil {
		return nil, err
	}
	p.client = client
	if local, err := client.LocalDevice(); err == nil {
		p.mu.Lock()
		p.local = &local
		p.mu.Unlock()
	}
	return client, nil
}

func (p *wechatPlugin) config() pluginConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg
}

func (p *wechatPlugin) onConfigChanged(raw map[string]any) {
	next := parseConfig(raw)
	p.mu.Lock()
	previous := p.cfg
	p.cfg = next
	p.mu.Unlock()
	if previous.SyncEnabled != next.SyncEnabled {
		p.wake()
	}
}

func (p *wechatPlugin) onClipboardChanged(event pluginapi.ClipboardChangedParams) {
	if event.Origin == pluginapi.PluginOrigin(pluginID) {
		return
	}
	switch event.Kind {
	case pluginapi.ClipboardKindText:
		if event.Text == "" {
			return
		}
	case pluginapi.ClipboardKindImage:
		if event.ImagePath == "" {
			return
		}
	default:
		return
	}
	// Keep only the newest clipboard event so slow networks never build a
	// backlog of stale values.
	select {
	case p.sendCh <- event:
	default:
		select {
		case <-p.sendCh:
		default:
		}
		select {
		case p.sendCh <- event:
		default:
		}
	}
	p.wake()
}

func (p *wechatPlugin) wake() {
	select {
	case p.wakeCh <- struct{}{}:
	default:
	}
}

func (p *wechatPlugin) wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-p.wakeCh:
		return true
	case <-timer.C:
		return true
	}
}

func (p *wechatPlugin) notice(key, kind, title, message string) {
	p.mu.Lock()
	last := p.notices[key]
	if time.Since(last) < noticeRepeatWindow {
		p.mu.Unlock()
		return
	}
	p.notices[key] = time.Now()
	server := p.server
	p.mu.Unlock()
	if server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Notify(ctx, pluginapi.NotifyParams{Kind: kind, Title: title, Message: message})
}

func (p *wechatPlugin) setError(message string) {
	p.mu.Lock()
	p.lastError = message
	p.lastErrorAt = time.Now().Format(time.RFC3339)
	p.mu.Unlock()
}

func (p *wechatPlugin) clearError() {
	p.mu.Lock()
	p.lastError = ""
	p.lastErrorAt = ""
	p.mu.Unlock()
}

func (p *wechatPlugin) updatePaired(paired bool, devices []wxime.Device) {
	p.mu.Lock()
	p.paired = paired
	if paired {
		p.devices = append([]wxime.Device(nil), devices...)
		p.pairing = "paired"
		p.pairingError = ""
	} else {
		p.devices = nil
		if p.pairing == "paired" {
			p.pairing = "idle"
		}
	}
	p.mu.Unlock()
}

func (p *wechatPlugin) command(ctx context.Context, name string, input map[string]any) (pluginapi.CommandResult, error) {
	switch name {
	case "status":
		return pluginapi.CommandResult{Data: p.statusData()}, nil
	case "pair":
		code, _ := input["code"].(string)
		return p.commandPair(code)
	case "cancel-pairing":
		return p.commandCancelPairing()
	case "send":
		text, _ := input["text"].(string)
		if strings.TrimSpace(text) == "" {
			return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, "text is required")
		}
		if !p.isPaired() {
			return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeConflict, "设备尚未完成配对，无法发送")
		}
		if err := p.enqueueText(text); err != nil {
			return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeConflict, err.Error())
		}
		return pluginapi.CommandResult{Message: "queued"}, nil
	default:
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeMethodNotFound, fmt.Sprintf("unknown command %q", name))
	}
}

func (p *wechatPlugin) enqueueText(text string) error {
	if text == "" {
		return errors.New("text is empty")
	}
	if len(text) > 1<<20 {
		return errors.New("text exceeds 1 MiB")
	}
	event := pluginapi.ClipboardChangedParams{Kind: pluginapi.ClipboardKindText, Text: text, Origin: "command"}
	select {
	case p.sendCh <- event:
	default:
		select {
		case <-p.sendCh:
		default:
		}
		select {
		case p.sendCh <- event:
		default:
		}
	}
	p.wake()
	return nil
}

func (p *wechatPlugin) statusData() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	devices := make([]wxime.Device, len(p.devices))
	copy(devices, p.devices)
	var local any
	if p.local != nil {
		local = *p.local
	}
	pairing := p.pairing
	if p.paired {
		pairing = "paired"
	}
	return map[string]any{
		"paired":         p.paired,
		"pairing":        pairing,
		"pairingError":   p.pairingError,
		"devices":        devices,
		"local":          local,
		"syncEnabled":    p.cfg.SyncEnabled,
		"syncImages":     p.cfg.SyncImages,
		"deviceName":     p.cfg.DeviceName,
		"pollInterval":   int(p.cfg.PollInterval / time.Second),
		"sent":           p.sent,
		"received":       p.received,
		"lastSentAt":     p.lastSentAt,
		"lastReceivedAt": p.lastReceivedAt,
		"lastError":      p.lastError,
		"lastErrorAt":    p.lastErrorAt,
	}
}
