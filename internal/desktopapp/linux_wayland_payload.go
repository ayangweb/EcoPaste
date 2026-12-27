//go:build linux

package desktopapp

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/native/linux"
	"github.com/nsgo-dev/nsgo/desktop"
)

func canonicalWaylandMIME(mime string) string {
	parts := strings.Split(mime, ";")
	for index := range parts {
		parts[index] = strings.ToLower(strings.TrimSpace(parts[index]))
	}
	return strings.Join(parts, ";")
}

func parseWaylandURIList(data []byte) []string {
	var uris []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		uris = append(uris, line)
	}
	return uris
}

// waylandPayloadFromSelection turns the offered MIME types of one selection
// revision into the clipboard payload precedence used everywhere else: files,
// image, rich text with a plain fallback, then plain text. With keepAll every
// offered format is read into the same payload instead of stopping at the
// first one.
func waylandPayloadFromSelection(
	ctx context.Context,
	revision uint64,
	offered []string,
	read func(context.Context, uint64, string) ([]byte, error),
	keepAll bool,
) (clipboard.Payload, error) {
	byKey := make(map[string]string, len(offered))
	for _, mime := range offered {
		key := canonicalWaylandMIME(mime)
		if key == "" {
			continue
		}
		if _, exists := byKey[key]; !exists {
			byKey[key] = mime
		}
	}
	pick := func(keys ...string) (string, bool) {
		for _, key := range keys {
			if mime, ok := byKey[key]; ok {
				return mime, true
			}
		}
		return "", false
	}
	if keepAll {
		return waylandPayloadAllFormats(ctx, revision, pick, read)
	}

	if mime, ok := pick("text/uri-list"); ok {
		data, err := read(ctx, revision, mime)
		if err != nil {
			return clipboard.Payload{}, err
		}
		if paths := localPathsFromURIs(parseWaylandURIList(data)); len(paths) > 0 {
			return clipboard.Payload{Files: paths}, nil
		}
	}
	if mime, ok := pick("image/png"); ok {
		data, err := read(ctx, revision, mime)
		if err != nil {
			if errors.Is(err, linux.ErrWaylandSelectionChanged) || ctx.Err() != nil {
				return clipboard.Payload{}, err
			}
			slog.Warn("read Wayland clipboard image", "module", "desktopapp.clipboard", "error", err)
		} else if len(data) > 0 {
			return clipboard.Payload{PNG: data}, nil
		}
	}
	textMime, ok := pick("text/plain;charset=utf-8", "utf8_string", "text/plain", "string", "text")
	if !ok {
		return clipboard.Payload{}, nil
	}
	data, err := read(ctx, revision, textMime)
	if err != nil {
		return clipboard.Payload{}, err
	}
	payload := clipboard.Payload{Text: string(data)}
	if payload.Text == "" {
		return payload, nil
	}
	if err := readWaylandRichText(ctx, revision, pick, read, &payload); err != nil {
		return clipboard.Payload{}, err
	}
	return payload, nil
}

type waylandMIMEPicker func(keys ...string) (string, bool)

// waylandPayloadAllFormats collects local files, PNG, plain text and both rich
// text formats from the same selection revision. Missing or unreadable
// optional representations are skipped; a selection change still aborts.
func waylandPayloadAllFormats(
	ctx context.Context,
	revision uint64,
	pick waylandMIMEPicker,
	read func(context.Context, uint64, string) ([]byte, error),
) (clipboard.Payload, error) {
	var payload clipboard.Payload
	var optionalErr error
	if mime, ok := pick("text/uri-list"); ok {
		data, err := read(ctx, revision, mime)
		if err != nil {
			if errors.Is(err, linux.ErrWaylandSelectionChanged) || ctx.Err() != nil {
				return clipboard.Payload{}, err
			}
			slog.Warn("read Wayland clipboard files", "module", "desktopapp.clipboard", "error", err)
			optionalErr = err
		} else {
			payload.Files = localPathsFromURIs(parseWaylandURIList(data))
		}
	}
	if mime, ok := pick("image/png"); ok {
		data, err := read(ctx, revision, mime)
		if err != nil {
			if errors.Is(err, linux.ErrWaylandSelectionChanged) || ctx.Err() != nil {
				return clipboard.Payload{}, err
			}
			slog.Warn("read Wayland clipboard image", "module", "desktopapp.clipboard", "error", err)
			if optionalErr == nil {
				optionalErr = err
			}
		} else if len(data) > 0 {
			payload.PNG = data
		}
	}
	textMime, ok := pick("text/plain;charset=utf-8", "utf8_string", "text/plain", "string", "text")
	if ok {
		data, err := read(ctx, revision, textMime)
		if err != nil {
			if errors.Is(err, linux.ErrWaylandSelectionChanged) || ctx.Err() != nil {
				return clipboard.Payload{}, err
			}
			slog.Warn("read Wayland clipboard text", "module", "desktopapp.clipboard", "error", err)
			if optionalErr == nil {
				optionalErr = err
			}
		} else {
			payload.Text = string(data)
		}
	}
	if payload.Text != "" {
		if err := readWaylandRichText(ctx, revision, pick, read, &payload); err != nil {
			return clipboard.Payload{}, err
		}
	}
	if len(payload.Files) == 0 && len(payload.PNG) == 0 && payload.Text == "" {
		return clipboard.Payload{}, optionalErr
	}
	return payload, nil
}

func readWaylandRichText(
	ctx context.Context,
	revision uint64,
	pick waylandMIMEPicker,
	read func(context.Context, uint64, string) ([]byte, error),
	payload *clipboard.Payload,
) error {
	if mime, ok := pick("text/html"); ok {
		switch html, err := read(ctx, revision, mime); {
		case err == nil:
			payload.HTML = string(html)
		case errors.Is(err, linux.ErrWaylandSelectionChanged):
			return err
		default:
			slog.Debug("read Wayland HTML clipboard", "module", "desktopapp.clipboard", "error", err)
		}
	}
	if mime, ok := pick("text/rtf", "application/rtf"); ok {
		switch rtf, err := read(ctx, revision, mime); {
		case err == nil:
			payload.RTF = string(rtf)
		case errors.Is(err, linux.ErrWaylandSelectionChanged):
			return err
		default:
			slog.Debug("read Wayland RTF clipboard", "module", "desktopapp.clipboard", "error", err)
		}
	}
	return nil
}

func (r *linuxClipboardRuntime) readWaylandSnapshot() (clipboard.Payload, clipboard.SourceApp, error) {
	ctx, cancel := context.WithTimeout(r.ctx, linuxClipboardReadTimeout)
	defer cancel()
	front := make(chan desktop.FrontmostAppInfo, 1)
	r.app.Post(func() {
		front <- desktop.FrontmostApp(r.app)
	})
	keepAll := r.store != nil && r.store.Snapshot().Clipboard.Capture.KeepAllFormats
	revision, offered := r.wayland.Selection()
	payload, err := waylandPayloadFromSelection(ctx, revision, offered, r.wayland.ReadMIME, keepAll)
	if err != nil {
		return clipboard.Payload{}, clipboard.SourceApp{}, err
	}
	var frontmost desktop.FrontmostAppInfo
	select {
	case frontmost = <-front:
	case <-ctx.Done():
		return clipboard.Payload{}, clipboard.SourceApp{}, ctx.Err()
	}
	iconFile := r.iconCache.File(frontmost.ID, frontmost.Name, frontmost.PID)
	source := clipboard.SourceApp{ID: frontmost.ID, Name: frontmost.Name, IconFile: iconFile}
	return payload, source, nil
}
