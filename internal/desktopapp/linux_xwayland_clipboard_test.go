//go:build linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/native/linux"
)

func TestX11ClipboardPayloadPrecedence(t *testing.T) {
	files := x11ClipboardPayload(linux.X11ClipboardData{
		URIList: "file:///tmp/report.txt\r\n# comment\r\nfile:///tmp/second.txt\r\n",
		PNG:     []byte("png"),
		Text:    "plain",
		HTML:    "<b>plain</b>",
	}, false)
	if len(files.Files) != 2 || files.Files[0] != "/tmp/report.txt" || files.Files[1] != "/tmp/second.txt" {
		t.Fatalf("files payload = %+v", files)
	}

	image := x11ClipboardPayload(linux.X11ClipboardData{
		URIList: "file://remote-host/share/a.txt\n",
		PNG:     []byte("png"),
		Text:    "plain",
	}, false)
	if string(image.PNG) != "png" || image.Text != "" {
		t.Fatalf("image payload = %+v", image)
	}

	rich := x11ClipboardPayload(linux.X11ClipboardData{
		Text: "Rich text",
		HTML: "<p><b>Rich</b> text</p>",
		RTF:  `{\rtf1 Rich text}`,
	}, false)
	if rich.Text != "Rich text" || rich.HTML != "<p><b>Rich</b> text</p>" || rich.RTF != `{\rtf1 Rich text}` {
		t.Fatalf("rich payload = %+v", rich)
	}

	plain := x11ClipboardPayload(linux.X11ClipboardData{Text: "only text"}, false)
	if plain.Text != "only text" || plain.HTML != "" || plain.RTF != "" {
		t.Fatalf("plain payload = %+v", plain)
	}
}

func TestX11ClipboardPayloadKeepAll(t *testing.T) {
	payload := x11ClipboardPayload(linux.X11ClipboardData{
		URIList: "file:///tmp/report.txt\r\n",
		PNG:     []byte("png"),
		Text:    "plain",
		HTML:    "<b>plain</b>",
		RTF:     `{\rtf1 plain}`,
	}, true)
	if len(payload.Files) != 1 || payload.Files[0] != "/tmp/report.txt" ||
		string(payload.PNG) != "png" || payload.Text != "plain" ||
		payload.HTML != "<b>plain</b>" || payload.RTF != `{\rtf1 plain}` {
		t.Fatalf("payload = %+v, want every format", payload)
	}

	remote := x11ClipboardPayload(linux.X11ClipboardData{
		URIList: "file://remote-host/share/a.txt\n",
		Text:    "plain",
	}, true)
	if len(remote.Files) != 0 || remote.Text != "plain" {
		t.Fatalf("remote payload = %+v, want text without remote file", remote)
	}
}
