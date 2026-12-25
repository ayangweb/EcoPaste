//go:build linux

package desktopapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/native/linux"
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

func TestWaylandPayloadPrefersFiles(t *testing.T) {
	var reads []string
	read := func(_ context.Context, revision uint64, mime string) ([]byte, error) {
		if revision != 7 {
			t.Fatalf("revision = %d, want 7", revision)
		}
		reads = append(reads, mime)
		if mime != "text/uri-list" {
			t.Fatalf("unexpected MIME %q", mime)
		}
		return []byte("# comment\r\nfile:///tmp/a%20b.txt\r\nfile:///tmp/c\r\n"), nil
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 7, []string{"text/plain;charset=utf-8", "text/uri-list"}, read, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/tmp/a b.txt", "/tmp/c"}
	if !reflect.DeepEqual(payload.Files, want) || payload.Text != "" {
		t.Fatalf("payload = %+v, want files %#v", payload, want)
	}
	if len(reads) != 1 {
		t.Fatalf("reads = %#v, want only uri-list", reads)
	}
}

func TestWaylandPayloadFallsBackFromNonLocalURIs(t *testing.T) {
	var reads []string
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		reads = append(reads, mime)
		switch mime {
		case "text/uri-list":
			return []byte("https://example.com/x\n"), nil
		case "text/plain; charset=UTF-8":
			return []byte("fallback"), nil
		}
		return nil, errors.New("unexpected MIME " + mime)
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 3, []string{"text/uri-list", "text/plain; charset=UTF-8"}, read, false)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Text != "fallback" || len(payload.Files) != 0 {
		t.Fatalf("payload = %+v, want text fallback", payload)
	}
	if len(reads) != 2 || reads[1] != "text/plain; charset=UTF-8" {
		t.Fatalf("reads = %#v, want original offered MIME", reads)
	}
}

func TestWaylandPayloadPrefersImageOverText(t *testing.T) {
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		if mime != "image/png" {
			t.Fatalf("unexpected MIME %q", mime)
		}
		return []byte("png-bytes"), nil
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 1, []string{"text/plain", "image/png"}, read, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload.PNG) != "png-bytes" || payload.Text != "" {
		t.Fatalf("payload = %+v, want only PNG", payload)
	}
}

func TestWaylandPayloadReadsRichTextWithPlain(t *testing.T) {
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		switch mime {
		case "text/plain; charset=utf-8":
			return []byte("plain"), nil
		case "text/html":
			return []byte("<b>plain</b>"), nil
		case "text/rtf":
			return []byte(`{\rtf1 plain}`), nil
		}
		return nil, errors.New("unexpected MIME " + mime)
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 4, []string{"text/html", "text/plain; charset=utf-8", "text/rtf"}, read, false)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Text != "plain" || payload.HTML != "<b>plain</b>" || payload.RTF != `{\rtf1 plain}` {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestWaylandPayloadKeepsPlainWhenRichReadFails(t *testing.T) {
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		switch mime {
		case "text/plain":
			return []byte("plain"), nil
		case "text/html":
			return nil, context.DeadlineExceeded
		}
		return nil, errors.New("unexpected MIME " + mime)
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 5, []string{"text/html", "text/plain"}, read, false)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Text != "plain" || payload.HTML != "" {
		t.Fatalf("payload = %+v, want plain without rich text", payload)
	}
}

func TestWaylandRichSelectionCarriesRichAndPlainRepresentations(t *testing.T) {
	mimes, data := waylandRichSelection(clipboard.WritePayload{
		Text: "Rich one", HTML: "<p><b>Rich</b> one</p>",
	})
	want := []string{"text/html", "text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING"}
	if !reflect.DeepEqual(mimes, want) {
		t.Fatalf("mimes = %#v, want %#v", mimes, want)
	}
	if string(data["text/html"]) != "<p><b>Rich</b> one</p>" {
		t.Fatalf("html = %q", data["text/html"])
	}
	for _, mime := range []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING"} {
		if string(data[mime]) != "Rich one" {
			t.Fatalf("%s = %q, want plain text", mime, data[mime])
		}
	}

	rtfOnly, rtfData := waylandRichSelection(clipboard.WritePayload{Text: "Rich two", RTF: `{\rtf1 Rich two}`})
	if !reflect.DeepEqual(rtfOnly[:2], []string{"text/rtf", "text/plain;charset=utf-8"}) {
		t.Fatalf("RTF mimes = %#v", rtfOnly)
	}
	if string(rtfData["text/rtf"]) != `{\rtf1 Rich two}` {
		t.Fatalf("rtf = %q", rtfData["text/rtf"])
	}

	bare, bareData := waylandRichSelection(clipboard.WritePayload{HTML: "<i>only</i>"})
	if !reflect.DeepEqual(bare, []string{"text/html"}) || len(bareData) != 1 {
		t.Fatalf("bare HTML selection = %#v / %#v, want only text/html", bare, bareData)
	}
	if empty, _ := waylandRichSelection(clipboard.WritePayload{}); len(empty) != 0 {
		t.Fatalf("empty payload offered %#v", empty)
	}
}

func TestWaylandPayloadReportsSelectionChange(t *testing.T) {
	read := func(_ context.Context, _ uint64, _ string) ([]byte, error) {
		return nil, linux.ErrWaylandSelectionChanged
	}
	_, err := waylandPayloadFromSelection(context.Background(), 6, []string{"text/plain"}, read, false)
	if !errors.Is(err, linux.ErrWaylandSelectionChanged) {
		t.Fatalf("err = %v, want ErrWaylandSelectionChanged", err)
	}
}

func TestWaylandPayloadKeepAllReadsEveryFormat(t *testing.T) {
	reads := make([]string, 0, 5)
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		reads = append(reads, mime)
		switch mime {
		case "text/uri-list":
			return []byte("file:///tmp/a.txt\r\n"), nil
		case "image/png":
			return []byte("png-bytes"), nil
		case "text/plain;charset=utf-8":
			return []byte("plain"), nil
		case "text/html":
			return []byte("<b>plain</b>"), nil
		case "text/rtf":
			return []byte(`{\rtf1 plain}`), nil
		}
		return nil, errors.New("unexpected MIME " + mime)
	}
	offered := []string{
		"text/uri-list", "image/png", "text/plain;charset=utf-8",
		"text/html", "text/rtf",
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 9, offered, read, true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(payload.Files, []string{"/tmp/a.txt"}) ||
		string(payload.PNG) != "png-bytes" || payload.Text != "plain" ||
		payload.HTML != "<b>plain</b>" || payload.RTF != `{\rtf1 plain}` {
		t.Fatalf("payload = %+v, want every format", payload)
	}
	if len(reads) != len(offered) {
		t.Fatalf("reads = %#v, want all %d MIME types", reads, len(offered))
	}
}

func TestWaylandPayloadKeepAllSkipsFailedImageAndRemoteFiles(t *testing.T) {
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		switch mime {
		case "text/uri-list":
			return []byte("https://example.com/file\n"), nil
		case "image/png":
			return nil, context.DeadlineExceeded
		case "text/plain":
			return []byte("plain"), nil
		case "application/rtf":
			return []byte(`{\rtf1 plain}`), nil
		}
		return nil, errors.New("unexpected MIME " + mime)
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 10,
		[]string{"text/uri-list", "image/png", "text/plain", "application/rtf"}, read, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload.Files) != 0 || len(payload.PNG) != 0 || payload.Text != "plain" || payload.RTF != `{\rtf1 plain}` {
		t.Fatalf("payload = %+v, want text and RTF without failed image or remote file", payload)
	}
}

func TestWaylandPayloadKeepAllSkipsFailedOptionalTargets(t *testing.T) {
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		switch mime {
		case "text/uri-list", "text/plain":
			return nil, context.DeadlineExceeded
		case "image/png":
			return []byte("png-bytes"), nil
		}
		return nil, errors.New("unexpected MIME " + mime)
	}
	payload, err := waylandPayloadFromSelection(context.Background(), 10,
		[]string{"text/uri-list", "image/png", "text/plain"}, read, true)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload.PNG) != "png-bytes" || len(payload.Files) != 0 || payload.Text != "" {
		t.Fatalf("payload = %+v, want image without failed files or text", payload)
	}

	onlyFailed := func(context.Context, uint64, string) ([]byte, error) {
		return nil, context.DeadlineExceeded
	}
	if _, err := waylandPayloadFromSelection(context.Background(), 11,
		[]string{"text/plain"}, onlyFailed, true); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the sole target's failure surfaced", err)
	}
}

func TestWaylandPayloadKeepAllStopsOnSelectionChange(t *testing.T) {
	read := func(_ context.Context, _ uint64, mime string) ([]byte, error) {
		if mime == "image/png" {
			return nil, linux.ErrWaylandSelectionChanged
		}
		return []byte("plain"), nil
	}
	_, err := waylandPayloadFromSelection(context.Background(), 11,
		[]string{"image/png", "text/plain"}, read, true)
	if !errors.Is(err, linux.ErrWaylandSelectionChanged) {
		t.Fatalf("err = %v, want ErrWaylandSelectionChanged", err)
	}
}

func TestPayloadFingerprintIgnoresExtraFormatsForSameBase(t *testing.T) {
	text := payloadFingerprint(clipboard.Payload{Text: "plain"})
	textWithRich := payloadFingerprint(clipboard.Payload{Text: "plain", HTML: "<b>plain</b>", RTF: `{\rtf1 plain}`})
	if text != textWithRich {
		t.Fatalf("rich text changed the text fingerprint: %q != %q", text, textWithRich)
	}
	files := payloadFingerprint(clipboard.Payload{Files: []string{"/tmp/a.txt"}})
	filesWithText := payloadFingerprint(clipboard.Payload{Files: []string{"/tmp/a.txt"}, Text: "a.txt"})
	if files != filesWithText {
		t.Fatalf("text changed the files fingerprint: %q != %q", files, filesWithText)
	}
}

func TestParseWaylandURIList(t *testing.T) {
	got := parseWaylandURIList([]byte("# comment\r\n file:///tmp/a.txt \r\n\r\nfile:///tmp/b.txt\n"))
	want := []string{"file:///tmp/a.txt", "file:///tmp/b.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("URIs = %#v, want %#v", got, want)
	}
}

func TestDetectLinuxDisplay(t *testing.T) {
	envWith := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	cases := []struct {
		name          string
		displayServer string
		env           map[string]string
		want          linuxDisplayKind
	}{
		{name: "native x11", displayServer: "x11", want: linuxDisplayX11},
		{name: "native wayland", displayServer: "wayland", env: map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, want: linuxDisplayWayland},
		{name: "xwayland by wayland display", displayServer: "x11", env: map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, want: linuxDisplayXWayland},
		{name: "xwayland by session type", displayServer: "x11", env: map[string]string{"XDG_SESSION_TYPE": "wayland"}, want: linuxDisplayXWayland},
		{name: "wayland session without gdk backend", displayServer: "", env: map[string]string{"WAYLAND_DISPLAY": "wayland-1"}, want: linuxDisplayXWayland},
		{name: "unknown defaults to x11", displayServer: "", want: linuxDisplayX11},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := detectLinuxDisplay(test.displayServer, envWith(test.env)); got != test.want {
				t.Fatalf("detectLinuxDisplay(%q, env) = %q, want %q", test.displayServer, got, test.want)
			}
		})
	}
	if !linuxDisplayX11.nativeX11() || !(linuxDisplayKind("")).nativeX11() {
		t.Fatal("X11 and zero display kinds must use the native X11 path")
	}
	if linuxDisplayWayland.nativeX11() || linuxDisplayXWayland.nativeX11() {
		t.Fatal("Wayland and XWayland must not use the native X11 path")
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
