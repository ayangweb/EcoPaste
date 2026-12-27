package pluginservice

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const maxPluginImageBytes = 16 << 20

// WriteClipboard writes plugin-provided text or an image to the system
// pasteboard, records it in history, signals the UI, publishes the clipboard
// change event and queues OCR for images.
func (s *Service) WriteClipboard(ctx context.Context, pluginID string, params pluginapi.ClipboardWriteParams) (pluginapi.ClipboardWriteResult, error) {
	service := s.Clipboard()
	if service == nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "clipboard service is unavailable")
	}
	payload, err := clipboardPayloadFromPlugin(params)
	if err != nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeInvalidParams, err.Error())
	}
	if service.Writer == nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "pasteboard writer is unavailable")
	}
	write := func() (int, bool, error) {
		return service.Writer.Write(clipboard.WritePayload{Text: payload.Text, PNG: payload.PNG})
	}
	var writeErr error
	if service.Guard != nil {
		writeErr = service.Guard.Write(write)
	} else {
		_, _, writeErr = write()
	}
	if writeErr != nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "write pasteboard: "+writeErr.Error())
	}
	id, captured, _, err := service.CaptureDetailed(ctx, payload, clipboard.SourceApp{})
	if err != nil {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "record clipboard item: "+err.Error())
	}
	if !captured {
		return pluginapi.ClipboardWriteResult{}, pluginapi.NewError(pluginapi.CodeUnavailable, "clipboard content was not accepted by history policy")
	}
	if s.opts.Signal != nil {
		s.opts.Signal()
	}
	s.PublishClipboardEvent(payload, pluginapi.PluginOrigin(pluginID), id)
	if len(payload.PNG) > 0 {
		s.EnqueueOCR(id)
	}
	return pluginapi.ClipboardWriteResult{ItemID: id}, nil
}

// Notify forwards a plugin notice to the platform notifier.
func (s *Service) Notify(pluginID string, notice pluginapi.NotifyParams) {
	if s == nil || s.opts.Notify == nil {
		return
	}
	s.opts.Notify(pluginID, notice)
}

func clipboardPayloadFromPlugin(params pluginapi.ClipboardWriteParams) (clipboard.Payload, error) {
	switch {
	case params.Text != "":
		return clipboard.Payload{Text: params.Text}, nil
	case params.ImageBase64 != "":
		data, err := base64.StdEncoding.DecodeString(params.ImageBase64)
		if err != nil {
			return clipboard.Payload{}, fmt.Errorf("imageBase64 is not valid base64")
		}
		pngBytes, err := normalizePluginPNG(data)
		if err != nil {
			return clipboard.Payload{}, err
		}
		return clipboard.Payload{PNG: pngBytes}, nil
	case params.ImagePath != "":
		data, err := readPluginImageFile(params.ImagePath)
		if err != nil {
			return clipboard.Payload{}, err
		}
		pngBytes, err := normalizePluginPNG(data)
		if err != nil {
			return clipboard.Payload{}, err
		}
		return clipboard.Payload{PNG: pngBytes}, nil
	}
	return clipboard.Payload{}, fmt.Errorf("text, imageBase64 or imagePath is required")
}

func readPluginImageFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read imagePath: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("imagePath is a directory")
	}
	if info.Size() > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxPluginImageBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read imagePath: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPluginImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read imagePath: %w", err)
	}
	if len(data) > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxPluginImageBytes)
	}
	return data, nil
}

// normalizePluginPNG validates that data is a decodable image and converts
// non-PNG formats (JPEG, GIF) to PNG so the pasteboard always receives PNG.
func normalizePluginPNG(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("image is empty")
	}
	if len(data) > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes", maxPluginImageBytes)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("image is not decodable: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, fmt.Errorf("image has invalid dimensions")
	}
	if format == "png" {
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			return nil, fmt.Errorf("image is not decodable: %w", err)
		}
		return data, nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("image is not decodable: %w", err)
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, decoded); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	if buffer.Len() > maxPluginImageBytes {
		return nil, fmt.Errorf("image exceeds %d bytes after conversion", maxPluginImageBytes)
	}
	return buffer.Bytes(), nil
}

// PublishClipboardEvent forwards a clipboard change to plugins holding
// clipboard.read. origin is empty for external copies and plugin:<id> for
// writes made through a plugin.
func (s *Service) PublishClipboardEvent(payload clipboard.Payload, origin, itemID string) {
	if s == nil {
		return
	}
	manager := s.Manager()
	if manager == nil {
		return
	}
	event := pluginapi.ClipboardChangedParams{Origin: origin}
	switch {
	case len(payload.Files) > 0:
		event.Kind = pluginapi.ClipboardKindFiles
		event.Files = append([]string(nil), payload.Files...)
	case len(payload.PNG) > 0:
		event.Kind = pluginapi.ClipboardKindImage
		event.ImagePath = s.ItemImagePath(context.Background(), itemID)
	case payload.Text != "" || payload.HTML != "" || payload.RTF != "":
		event.Kind = pluginapi.ClipboardKindText
		event.Text = payload.Text
	default:
		return
	}
	manager.PublishClipboardChanged(event)
}

// ItemImagePath resolves the stored file of a captured image item so plugins
// that need a file path can read it without the host copying the image again.
func (s *Service) ItemImagePath(ctx context.Context, itemID string) string {
	if s == nil || itemID == "" || s.opts.DB == nil || s.opts.Images == nil {
		return ""
	}
	item, err := s.opts.DB.FindByID(ctx, itemID)
	if err != nil || item == nil || item.Kind != database.KindImage || item.Content == "" {
		return ""
	}
	return s.opts.Images.OriginPath(item.Content)
}
