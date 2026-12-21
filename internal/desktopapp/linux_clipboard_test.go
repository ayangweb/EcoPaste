//go:build linux

package desktopapp

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
)

func TestPayloadFingerprintSeparatesKinds(t *testing.T) {
	text := payloadFingerprint(clipboard.Payload{Text: "same"})
	files := payloadFingerprint(clipboard.Payload{Files: []string{"same"}})
	png := payloadFingerprint(clipboard.Payload{PNG: []byte("same")})
	if text == files || text == png || files == png {
		t.Fatalf("fingerprints collided: text=%q files=%q png=%q", text, files, png)
	}
	again := payloadFingerprint(clipboard.Payload{Text: "same"})
	if again != text {
		t.Fatalf("text fingerprint changed: %q != %q", again, text)
	}
}

func TestImageFingerprintUsesDecodedPixels(t *testing.T) {
	encode := func(c color.NRGBA) []byte {
		m := image.NewNRGBA(image.Rect(0, 0, 4, 3))
		for y := 0; y < 3; y++ {
			for x := 0; x < 4; x++ {
				m.SetNRGBA(x, y, c)
			}
		}
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, m); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes()
	}
	red := encode(color.NRGBA{255, 0, 0, 255})
	blue := encode(color.NRGBA{0, 0, 255, 255})
	rgba := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			rgba.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	var reencoded bytes.Buffer
	if err := png.Encode(&reencoded, rgba); err != nil {
		t.Fatal(err)
	}
	first := payloadFingerprint(clipboard.Payload{PNG: red})
	samePixels := payloadFingerprint(clipboard.Payload{PNG: reencoded.Bytes()})
	if first != samePixels {
		t.Fatal("same pixels re-encoded with another PNG encoder got a different fingerprint")
	}
	if other := payloadFingerprint(clipboard.Payload{PNG: blue}); other == first {
		t.Fatal("different images got the same fingerprint")
	}
}

func TestConsumeSelfMatchesOnlyPendingWrite(t *testing.T) {
	runtime := &linuxClipboardRuntime{}
	payload := clipboard.Payload{Text: "copied by EcoPaste"}
	runtime.markSelf(payload)
	if !runtime.consumeSelf(payload) {
		t.Fatal("pending self write was not consumed")
	}
	if runtime.consumeSelf(payload) {
		t.Fatal("self write matched twice")
	}
	runtime.markSelf(clipboard.Payload{Text: "other"})
	if runtime.consumeSelf(payload) {
		t.Fatal("different payload matched pending self write")
	}
	if runtime.consumeSelf(clipboard.Payload{Text: "other"}) {
		t.Fatal("mismatched read left the pending write behind")
	}
}

func TestLocalPathsFromURIs(t *testing.T) {
	got := localPathsFromURIs([]string{
		"file:///home/eco/a%20b.txt",
		"file://localhost/home/eco/c",
		"file://remote-host/home/eco/d",
		"https://example.com/e",
		"file:///home/eco/../eco/f",
	})
	want := []string{"/home/eco/a b.txt", "/home/eco/c", "/home/eco/f"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local paths = %#v, want %#v", got, want)
	}
}
