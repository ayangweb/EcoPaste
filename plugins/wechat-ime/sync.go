package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	wxime "github.com/mkdir700/wx-ime-sdk/go"
)

const (
	maxSyncTextBytes  = 1 << 20
	maxSendAttempts   = 3
	reconnectInterval = 5 * time.Second
)

type pendingDelivery struct {
	item      *wxime.ReceivedClipboard
	delivered bool
}

type receiptAcknowledger interface {
	Acknowledge(ctx context.Context, id wxime.ReceivedID) error
}

// run is the plugin's only sync coordinator. It opens the SDK client lazily,
// tracks pairing state, polls for remote clipboard values and forwards local
// clipboard events. All network work stays inside this plugin process.
func (p *wechatPlugin) run(ctx context.Context) {
	defer p.runWG.Done()
	var pending *pendingDelivery
	for {
		if ctx.Err() != nil {
			return
		}
		cfg := p.config()
		if !cfg.SyncEnabled {
			if !p.wait(ctx, 15*time.Second) {
				return
			}
			continue
		}
		client, err := p.ensureClient(ctx, cfg.DeviceName)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			message := friendlyError(err)
			p.setError("连接微信输入法服务失败：" + message)
			p.notice("connect", pluginapi.NoticeWarning, "微信输入法连接失败", message)
			if !p.wait(ctx, reconnectBackoff) {
				return
			}
			continue
		}
		group, err := p.group(ctx, client)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, wxime.ErrClosed) {
				p.closeClient()
				continue
			}
			p.setError("查询配对状态失败：" + friendlyError(err))
			if !p.wait(ctx, reconnectInterval) {
				return
			}
			continue
		}
		if group == nil || len(group.Devices) < 2 {
			p.updatePaired(false, nil)
			// Unpaired: wait for a pairing command or re-check the group.
			if !p.wait(ctx, 8*time.Second) {
				return
			}
			continue
		}
		p.updatePaired(true, group.Devices)
		if pending == nil {
			p.clearError()
		}

		if pending != nil {
			var ok bool
			pending, ok = p.processPending(ctx, client, pending, cfg.PollInterval)
			if !ok {
				return
			}
			if pending != nil {
				continue
			}
		}

		pollCtx, cancelPoll := context.WithTimeout(ctx, 20*time.Second)
		received, err := client.PollClipboardOnce(pollCtx)
		cancelPoll()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, wxime.ErrClosed) {
				p.closeClient()
				continue
			}
			p.setError("拉取剪贴板失败：" + friendlyError(err))
			if !p.wait(ctx, cfg.PollInterval) {
				return
			}
			continue
		}
		if received != nil {
			pending = &pendingDelivery{item: received}
			var ok bool
			pending, ok = p.processPending(ctx, client, pending, cfg.PollInterval)
			if !ok {
				return
			}
			if pending != nil {
				continue
			}
		}

		select {
		case event := <-p.sendCh:
			if p.isPaired() {
				p.sendEvent(ctx, client, cfg, event)
			}
		default:
		}

		if !p.wait(ctx, cfg.PollInterval) {
			return
		}
	}
}

// processPending commits a remote receipt to the host at most once and keeps
// it pending until the server acknowledges it. A failed Acknowledge retries
// only the acknowledgement on the next tick so clipboard writes are not
// duplicated.
func (p *wechatPlugin) processPending(ctx context.Context, client receiptAcknowledger, pending *pendingDelivery, pollInterval time.Duration) (*pendingDelivery, bool) {
	if !pending.delivered {
		if err := p.deliver(ctx, pending.item); err != nil {
			p.setError("写入本机剪贴板失败：" + friendlyError(err))
			return pending, p.wait(ctx, pollInterval)
		}
		pending.delivered = true
		p.mu.Lock()
		p.received++
		p.lastReceivedAt = time.Now().Format(time.RFC3339)
		p.mu.Unlock()
	}
	if err := p.acknowledge(ctx, client, pending.item.ID); err != nil {
		p.setError("确认同步消息失败：" + friendlyError(err))
		return pending, p.wait(ctx, pollInterval)
	}
	p.clearError()
	return nil, true
}

func (p *wechatPlugin) isPaired() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paired
}

func (p *wechatPlugin) group(ctx context.Context, client *wxime.Client) (*wxime.Group, error) {
	groupCtx, cancel := context.WithTimeout(ctx, groupTimeout)
	defer cancel()
	group, err := client.Group(groupCtx)
	if errors.Is(err, wxime.ErrNotPaired) {
		return nil, nil
	}
	return group, err
}

func (p *wechatPlugin) deliver(ctx context.Context, received *wxime.ReceivedClipboard) error {
	server := p.server
	if server == nil {
		return errors.New("plugin server is not ready")
	}
	var params pluginapi.ClipboardWriteParams
	switch {
	case received.Content.Text != nil:
		params.Text = *received.Content.Text
	case received.Content.Image != nil:
		params.ImagePath = received.Content.Image.Path
	default:
		return errors.New("received clipboard has no content")
	}
	writeCtx, cancel := context.WithTimeout(ctx, clipboardTimeout)
	defer cancel()
	if _, err := server.WriteClipboard(writeCtx, params); err != nil {
		return err
	}
	return nil
}

func (p *wechatPlugin) acknowledge(ctx context.Context, client receiptAcknowledger, id wxime.ReceivedID) error {
	ackCtx, cancel := context.WithTimeout(ctx, clipboardTimeout)
	defer cancel()
	return client.Acknowledge(ackCtx, id)
}

func (p *wechatPlugin) sendEvent(ctx context.Context, client *wxime.Client, cfg pluginConfig, event pluginapi.ClipboardChangedParams) {
	switch event.Kind {
	case pluginapi.ClipboardKindText:
		p.sendText(ctx, client, event.Text)
	case pluginapi.ClipboardKindImage:
		if !cfg.SyncImages || event.ImagePath == "" {
			return
		}
		p.sendImage(ctx, client, event.ImagePath)
	}
}

func (p *wechatPlugin) sendText(ctx context.Context, client *wxime.Client, text string) {
	if len(text) == 0 {
		return
	}
	if len(text) > maxSyncTextBytes {
		p.notice("send-size", pluginapi.NoticeWarning, "文本过大，未同步", "超过 1 MiB 的文本不会通过微信输入法同步")
		return
	}
	digest := digestText(text)
	p.mu.Lock()
	if p.lastSentDigest == digest {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	var err error
	for attempt := 0; attempt < maxSendAttempts; attempt++ {
		sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
		_, err = client.SendText(sendCtx, text)
		cancel()
		if err == nil {
			break
		}
		if errors.Is(err, wxime.ErrNotPaired) {
			return
		}
		if errors.Is(err, wxime.ErrOutcomeUnknown) {
			// The server may have accepted the publication. Retrying could
			// duplicate the clipboard value, so surface it instead.
			p.setError("发送剪贴板结果未知，已停止自动重试")
			p.notice("send-unknown", pluginapi.NoticeWarning, "微信输入法同步结果未知", "无法确认内容是否已发送，为避免重复不会自动重试")
			return
		}
		if ctx.Err() != nil {
			return
		}
		if attempt+1 < maxSendAttempts {
			if !p.wait(ctx, time.Duration(attempt+1)*time.Second) {
				return
			}
		}
	}
	if err != nil {
		message := friendlyError(err)
		p.setError("发送剪贴板失败：" + message)
		p.notice("send-failed", pluginapi.NoticeWarning, "微信输入法同步失败", message)
		return
	}
	p.mu.Lock()
	p.lastSentDigest = digest
	p.sent++
	p.lastSentAt = time.Now().Format(time.RFC3339)
	p.mu.Unlock()
	p.clearError()
}

func (p *wechatPlugin) sendImage(ctx context.Context, client *wxime.Client, path string) {
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if _, err := client.SendImage(sendCtx, path); err != nil {
		if errors.Is(err, wxime.ErrNotPaired) {
			return
		}
		if errors.Is(err, wxime.ErrOutcomeUnknown) {
			p.setError("发送图片结果未知，已停止自动重试")
			p.notice("image-unknown", pluginapi.NoticeWarning, "微信输入法同步结果未知", "无法确认图片是否已发送，为避免重复不会自动重试")
			return
		}
		message := friendlyError(err)
		p.setError("发送图片失败：" + message)
		p.notice("image-failed", pluginapi.NoticeWarning, "微信输入法图片同步失败", message)
		return
	}
	p.mu.Lock()
	p.sent++
	p.lastSentAt = time.Now().Format(time.RFC3339)
	p.mu.Unlock()
	p.clearError()
}

func digestText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, wxime.ErrNotPaired):
		return "设备尚未完成配对"
	case errors.Is(err, wxime.ErrOutcomeUnknown):
		return "发送结果未知，不会自动重试"
	case errors.Is(err, wxime.ErrPairingInUse):
		return "已有配对正在进行中"
	case errors.Is(err, wxime.ErrIdentityInUse):
		return "设备身份正被其他进程占用"
	case errors.Is(err, wxime.ErrClosed):
		return "微信输入法客户端已关闭"
	case errors.Is(err, wxime.ErrCodeUnavailable):
		return "配对码不可用或已过期"
	case errors.Is(err, wxime.ErrConfirmationRequired):
		return "配对需要对方确认"
	case errors.Is(err, context.DeadlineExceeded):
		return "请求超时"
	case errors.Is(err, context.Canceled):
		return "操作已取消"
	}
	var business *wxime.BusinessError
	if errors.As(err, &business) {
		return fmt.Sprintf("微信输入法服务拒绝请求（状态 %d）", business.Status)
	}
	return err.Error()
}
