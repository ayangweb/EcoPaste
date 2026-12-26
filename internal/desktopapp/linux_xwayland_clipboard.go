//go:build linux

package desktopapp

import (
	"fmt"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/native/linux"
	"github.com/nsgo-dev/nsgo/desktop"
)

// x11ClipboardPayload applies the shared clipboard precedence to data read
// through the Xwayland clipboard bridge: local files first, then images, then
// rich text with its plain fallback. With keepAll every representation read
// from the selection is kept together.
func x11ClipboardPayload(data linux.X11ClipboardData, keepAll bool) clipboard.Payload {
	if keepAll {
		payload := clipboard.Payload{Text: data.Text, HTML: data.HTML, RTF: data.RTF, PNG: data.PNG}
		if data.URIList != "" {
			payload.Files = localPathsFromURIs(parseWaylandURIList([]byte(data.URIList)))
		}
		return payload
	}
	if data.URIList != "" {
		if paths := localPathsFromURIs(parseWaylandURIList([]byte(data.URIList))); len(paths) > 0 {
			return clipboard.Payload{Files: paths}
		}
	}
	if len(data.PNG) > 0 {
		return clipboard.Payload{PNG: data.PNG}
	}
	return clipboard.Payload{Text: data.Text, HTML: data.HTML, RTF: data.RTF}
}

func (r *linuxClipboardRuntime) readXwaylandSnapshot() (clipboard.Payload, clipboard.SourceApp, error) {
	data, err := linux.ReadX11Clipboard(linux.RichClipboardTimeout)
	if err != nil {
		return clipboard.Payload{}, clipboard.SourceApp{}, fmt.Errorf("read Xwayland clipboard: %w", err)
	}
	keepAll := r.store != nil && r.store.Snapshot().Clipboard.Capture.KeepAllFormats
	payload := x11ClipboardPayload(data, keepAll)
	front := make(chan desktop.FrontmostAppInfo, 1)
	r.app.Post(func() {
		front <- desktop.FrontmostApp(r.app)
	})
	var frontmost desktop.FrontmostAppInfo
	select {
	case frontmost = <-front:
	case <-r.ctx.Done():
		return clipboard.Payload{}, clipboard.SourceApp{}, r.ctx.Err()
	case <-time.After(500 * time.Millisecond):
		// Wayland does not expose a reliable foreground app; keep capture
		// working even if the query stalls.
	}
	iconFile := r.iconCache.File(frontmost.ID, frontmost.Name, frontmost.PID)
	source := clipboard.SourceApp{ID: frontmost.ID, Name: frontmost.Name, IconFile: iconFile}
	return payload, source, nil
}
