//go:build linux

package linux

import (
	"os"
	"testing"
	"time"
)

func TestReadX11ClipboardRoundTrip(t *testing.T) {
	if os.Getenv("ECOPASTE_X11_TESTS") == "" {
		t.Skip("set ECOPASTE_X11_TESTS=1 with DISPLAY to read the X11 clipboard")
	}
	html := "<p><b>Bridge</b> text</p>"
	rtf := `{\rtf1\ansi Bridge RTF}`
	text := "Bridge text"
	writer, err := WriteRichClipboard(html, rtf, text)
	if err != nil {
		t.Fatalf("WriteRichClipboard: %v", err)
	}
	defer writer.Close()
	data, err := ReadX11Clipboard(time.Second)
	if err != nil {
		t.Fatalf("ReadX11Clipboard: %v", err)
	}
	if data.Text != text || data.HTML != html || data.RTF != rtf {
		t.Fatalf("data = %+v, want text %q HTML %q RTF %q", data, text, html, rtf)
	}
	if data.URIList != "" || len(data.PNG) != 0 {
		t.Fatalf("unexpected non-text data: %+v", data)
	}
}
