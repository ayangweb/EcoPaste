package main

import (
	"context"
	"errors"
	"strings"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	wxime "github.com/mkdir700/wx-ime-sdk/go"
)

// commandPair starts joining the official IME using a six-digit code. The
// wait happens in the background so the RPC call returns immediately and the
// UI can show progress via the "status" command.
func (p *wechatPlugin) commandPair(rawCode string) (pluginapi.CommandResult, error) {
	code, err := wxime.ParsePairingCode(strings.TrimSpace(rawCode))
	if err != nil {
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, "配对码必须是 6 位数字")
	}
	p.mu.Lock()
	if p.pairCancel != nil {
		p.mu.Unlock()
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeConflict, "已有配对正在进行中")
	}
	if p.paired {
		p.mu.Unlock()
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeConflict, "当前设备已配对")
	}
	if p.ctx == nil {
		p.mu.Unlock()
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "插件尚未初始化")
	}
	pairCtx, cancel := context.WithCancel(p.ctx)
	pairDone := make(chan struct{})
	p.pairCancel = cancel
	p.pairDone = pairDone
	p.pairing = "starting"
	p.pairingError = ""
	deviceName := p.cfg.DeviceName
	p.mu.Unlock()

	go p.pairWorker(pairCtx, cancel, pairDone, deviceName, code)
	return pluginapi.CommandResult{Message: "pairing started", Data: map[string]any{"status": "pairing"}}, nil
}

func (p *wechatPlugin) pairWorker(ctx context.Context, cancel context.CancelFunc, done chan struct{}, deviceName string, code wxime.PairingCode) {
	defer cancel()
	defer func() {
		p.mu.Lock()
		p.pairCancel = nil
		p.pairDone = nil
		p.mu.Unlock()
		close(done)
	}()
	client, err := p.ensureClient(ctx, deviceName)
	if err != nil {
		p.failPairing("连接微信输入法服务失败：" + friendlyError(err))
		return
	}
	joinCtx, cancelJoin := context.WithTimeout(ctx, networkTimeout)
	session, err := client.Join(joinCtx, code)
	cancelJoin()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			p.setPairing("idle", "")
			return
		}
		p.failPairing("发起配对失败：" + friendlyError(err))
		return
	}
	defer session.Close()

	p.setPairing("waiting", "")
	waitCtx, cancelWait := context.WithTimeout(ctx, pairingWaitTimeout)
	group, peer, err := session.Wait(waitCtx)
	cancelWait()
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, wxime.ErrCanceled) {
			p.setPairing("idle", "")
			p.notice("pair-cancel", pluginapi.NoticeInfo, "已取消配对", "")
			return
		}
		p.failPairing("配对未完成：" + friendlyError(err))
		return
	}

	var devices []wxime.Device
	if group != nil {
		devices = group.Devices
	}
	p.mu.Lock()
	p.paired = true
	p.pairing = "paired"
	p.pairingError = ""
	p.devices = append([]wxime.Device(nil), devices...)
	p.mu.Unlock()
	if local, err := client.LocalDevice(); err == nil {
		p.mu.Lock()
		p.local = &local
		p.mu.Unlock()
	}
	peerName := ""
	if peer != nil {
		peerName = peer.Name
	}
	message := peerName
	if message == "" {
		message = "已完成设备配对"
	}
	p.notice("pair-success", pluginapi.NoticeSuccess, "微信输入法配对成功", message)
	p.wake()
}

func (p *wechatPlugin) commandCancelPairing() (pluginapi.CommandResult, error) {
	p.mu.Lock()
	cancel := p.pairCancel
	p.mu.Unlock()
	if cancel == nil {
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeConflict, "当前没有进行中的配对")
	}
	cancel()
	return pluginapi.CommandResult{Message: "cancelling"}, nil
}

func (p *wechatPlugin) setPairing(state, message string) {
	p.mu.Lock()
	p.pairing = state
	p.pairingError = message
	p.mu.Unlock()
}

func (p *wechatPlugin) failPairing(message string) {
	p.setPairing("failed", message)
	p.notice("pair-failed", pluginapi.NoticeWarning, "微信输入法配对失败", message)
	p.wake()
}
