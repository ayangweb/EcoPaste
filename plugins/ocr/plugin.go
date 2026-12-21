package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const (
	pluginID      = "ocr"
	pluginVersion = "0.1.0"
	pluginName    = "Image OCR"
)

type ocrPlugin struct {
	server *pluginapi.Server

	mu  sync.Mutex
	cfg ocrConfig
}

func newOCRPlugin() *ocrPlugin {
	return &ocrPlugin{cfg: defaultConfig()}
}

func (p *ocrPlugin) initialize(_ context.Context, params pluginapi.InitializeParams) (pluginapi.InitializeResult, error) {
	p.mu.Lock()
	p.cfg = parseConfig(params.Config)
	p.mu.Unlock()
	return pluginapi.InitializeResult{Name: pluginName, Version: pluginVersion}, nil
}

func (p *ocrPlugin) onConfigChanged(raw map[string]any) {
	cfg := parseConfig(raw)
	p.mu.Lock()
	p.cfg = cfg
	p.mu.Unlock()
}

func (p *ocrPlugin) config() ocrConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg
}

func (p *ocrPlugin) recognize(ctx context.Context, imagePath string, languages []string) (pluginapi.OCRRecognizeResult, error) {
	if err := ctx.Err(); err != nil {
		return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "OCR 请求已取消")
	}
	cfg := p.config()
	if strings.TrimSpace(imagePath) == "" {
		return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, "imagePath is required")
	}
	info, err := os.Stat(imagePath)
	if err != nil || info.IsDir() {
		return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, "imagePath is not a readable file")
	}
	effectiveLanguages := cfg.languageList(languages)

	provider := cfg.Provider
	if provider == "auto" {
		if nativeAvailable() {
			provider = "native"
		} else {
			provider = "remote"
		}
	}

	switch provider {
	case "native":
		if !nativeAvailable() {
			return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "系统原生 OCR 仅在 macOS 上可用，请改用第三方 OCR 服务")
		}
		text, err := recognizeNative(imagePath, strings.Join(effectiveLanguages, ","))
		if err != nil {
			return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeInternalError, err.Error())
		}
		return pluginapi.OCRRecognizeResult{Text: text, Provider: "native"}, nil
	case "remote":
		text, err := recognizeRemote(ctx, cfg, imagePath, effectiveLanguages)
		if err != nil {
			var rpcErr *pluginapi.RPCError
			if errors.As(err, &rpcErr) {
				return pluginapi.OCRRecognizeResult{}, rpcErr
			}
			return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, err.Error())
		}
		return pluginapi.OCRRecognizeResult{Text: text, Provider: "remote"}, nil
	default:
		return pluginapi.OCRRecognizeResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "不支持的 OCR 提供方")
	}
}

func (p *ocrPlugin) command(ctx context.Context, name string, input map[string]any) (pluginapi.CommandResult, error) {
	switch name {
	case "recognize":
		imagePath, _ := input["imagePath"].(string)
		result, err := p.recognize(ctx, imagePath, nil)
		if err != nil {
			return pluginapi.CommandResult{}, err
		}
		return pluginapi.CommandResult{
			Message: result.Text,
			Data:    map[string]any{"text": result.Text, "provider": result.Provider},
		}, nil
	case "status":
		cfg := p.config()
		return pluginapi.CommandResult{Data: map[string]any{
			"nativeAvailable":  nativeAvailable(),
			"provider":         cfg.Provider,
			"languages":        cfg.Languages,
			"remoteConfigured": strings.TrimSpace(cfg.Endpoint) != "" && strings.TrimSpace(cfg.ResponseTextPath) != "",
		}}, nil
	default:
		return pluginapi.CommandResult{}, pluginapi.NewError(pluginapi.CodeMethodNotFound, "unknown command "+name)
	}
}
