package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func pluginTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestClipboardPayloadFromPluginTextAndImages(t *testing.T) {
	payload, err := clipboardPayloadFromPlugin(pluginapi.ClipboardWriteParams{Text: "hello"})
	if err != nil || payload.Text != "hello" || len(payload.PNG) != 0 {
		t.Fatalf("text payload = %+v err=%v", payload, err)
	}

	pngBytes := pluginTestPNG(t)
	payload, err = clipboardPayloadFromPlugin(pluginapi.ClipboardWriteParams{ImageBase64: base64.StdEncoding.EncodeToString(pngBytes)})
	if err != nil || !bytes.Equal(payload.PNG, pngBytes) {
		t.Fatalf("png payload mismatch: err=%v len=%d", err, len(payload.PNG))
	}

	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var jpegBuffer bytes.Buffer
	if err := jpeg.Encode(&jpegBuffer, img, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, jpegBuffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	payload, err = clipboardPayloadFromPlugin(pluginapi.ClipboardWriteParams{ImagePath: path})
	if err != nil || len(payload.PNG) == 0 {
		t.Fatalf("jpeg path payload: err=%v len=%d", err, len(payload.PNG))
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(payload.PNG))
	if err != nil || format != "png" || config.Width != 3 || config.Height != 2 {
		t.Fatalf("converted image = %+v format=%s err=%v", config, format, err)
	}

	for name, params := range map[string]pluginapi.ClipboardWriteParams{
		"empty":      {},
		"bad base64": {ImageBase64: "!!!"},
		"not image":  {ImageBase64: base64.StdEncoding.EncodeToString([]byte("plain text"))},
		"bad path":   {ImagePath: filepath.Join(t.TempDir(), "missing.png")},
		"directory":  {ImagePath: t.TempDir()},
	} {
		if _, err := clipboardPayloadFromPlugin(params); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestBundledPluginsRootPrefersEnvironmentOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ECOPASTE_PLUGINS_DIR", dir)
	if got := bundledPluginsRoot(); got != dir {
		t.Fatalf("bundledPluginsRoot = %q, want %q", got, dir)
	}
}
