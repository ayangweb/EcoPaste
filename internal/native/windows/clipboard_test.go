//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"slices"
	"sync"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestValidatedPNGFallback(t *testing.T) {
	var encoded bytes.Buffer
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	source.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	if got := validatedPNG(encoded.Bytes()); !bytes.Equal(got, encoded.Bytes()) {
		t.Fatal("valid PNG-only clipboard data was rejected")
	}
	if got := validatedPNG([]byte("not a png")); got != nil {
		t.Fatalf("invalid PNG format bytes were accepted: %d bytes", len(got))
	}
	if got := validatedPNG(nil); got != nil {
		t.Fatal("empty PNG format bytes were accepted")
	}
	truncated := encoded.Bytes()[:encoded.Len()-4]
	if got := validatedPNG(truncated); got != nil {
		t.Fatalf("truncated PNG format bytes were accepted: %d bytes", len(got))
	}
}

func TestDecodeANSIText(t *testing.T) {
	if got := decodeANSI([]byte("legacy\x00ignored")); got != "legacy" {
		t.Fatalf("decodeANSI = %q, want legacy", got)
	}
	if got := decodeANSI(nil); got != "" {
		t.Fatalf("decodeANSI(nil) = %q", got)
	}
}

func TestHTMLRoundTrip(t *testing.T) {
	fragment := `<p lang="zh">你好 <b>世界</b></p>`
	wrapped := wrapHTML(fragment)
	if got := extractHTMLFragment([]byte(wrapped)); got != fragment {
		t.Fatalf("extractHTMLFragment() = %q, want %q", got, fragment)
	}
	if got := extractHTMLFragment([]byte("<b>raw</b>")); got != "<b>raw</b>" {
		t.Fatalf("raw HTML = %q, got %q", got, "<b>raw</b>")
	}
}

func TestExtractHTMLFragmentHeaderVariants(t *testing.T) {
	body := "<p>document body</p>"
	const headFormat = "sTaRtHtMl:\t%010d\r\nEnDhTmL: %010d\r\n"
	start := len(fmt.Sprintf(headFormat, 0, 0))
	doc := fmt.Sprintf(headFormat, start, start+len(body)) + body
	if got := extractHTMLFragment([]byte(doc)); got != body {
		t.Fatalf("lowercase header fragment = %q, want %q", got, body)
	}

	const fragmentFormat = "StartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	docLen := len(fmt.Sprintf(fragmentFormat, 0, 0, 0, 0)) + len(body)
	// Invalid fragment offsets fall back to the valid full-document range.
	doc = fmt.Sprintf(fragmentFormat, 0, docLen, 9999, 9999) + body
	if got := extractHTMLFragment([]byte(doc)); got != doc {
		t.Fatalf("invalid fragment fallback = %q, want full document %q", got, doc)
	}
	if got := extractHTMLFragment([]byte(body + "\x00\x00")); got != body {
		t.Fatalf("NUL-trimmed fallback = %q, want %q", got, body)
	}
}

func TestEncodeDropFilesLayout(t *testing.T) {
	files := []string{`C:\notes\a.txt`, `C:\文档\报告.docx`, `C:\emoji\😀.txt`}
	data := encodeDropFiles(files)
	if got := binary.LittleEndian.Uint32(data[0:4]); got != 20 {
		t.Fatalf("header size = %d, want 20", got)
	}
	offset := 20
	for _, want := range files {
		start := offset
		for offset+1 < len(data) && binary.LittleEndian.Uint16(data[offset:offset+2]) != 0 {
			offset += 2
		}
		if offset+1 >= len(data) {
			t.Fatalf("file list missing terminator after %q", want)
		}
		units := make([]uint16, 0, (offset-start)/2)
		for i := start; i < offset; i += 2 {
			units = append(units, binary.LittleEndian.Uint16(data[i:i+2]))
		}
		if got := string(utf16.Decode(units)); got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		offset += 2
	}
	if offset+2 != len(data) || binary.LittleEndian.Uint16(data[offset:offset+2]) != 0 {
		t.Fatalf("encoded length = %d, consumed %d; want trailing double NUL", len(data), offset)
	}
}

func TestUTF16ClipboardEncoding(t *testing.T) {
	roundTrips := []string{"", "hello", "你好世界", "a😀b", "invalid\xffbyte", "\uFFFD"}
	for _, text := range roundTrips {
		raw := encodeUTF16Z(text)
		units := utf16.Encode([]rune(text))
		if len(raw) != (len(units)+1)*2 {
			t.Fatalf("encodeUTF16Z(%q) length = %d, want %d", text, len(raw), (len(units)+1)*2)
		}
		for i, unit := range units {
			if got := binary.LittleEndian.Uint16(raw[i*2:]); got != unit {
				t.Fatalf("encodeUTF16Z(%q)[%d] = %#x, want %#x", text, i, got, unit)
			}
		}
		if got := decodeUTF16Z(raw); got != string(utf16.Decode(units)) {
			t.Fatalf("decodeUTF16Z(encodeUTF16Z(%q)) = %q, want %q", text, got, string(utf16.Decode(units)))
		}
	}

	cases := [][]uint16{
		{'h', 'i'},
		{'你', '好'},
		{0xD83D, 0xDE00},
		{0xD800},
		{0xDC00},
		{0xD83D, 'a'},
		{0xD800, 0xDC00},
		{0xDC00, 0xD83D, 0xDE00},
	}
	for _, units := range cases {
		raw := make([]byte, 0, (len(units)+1)*2)
		for _, unit := range units {
			raw = binary.LittleEndian.AppendUint16(raw, unit)
		}
		raw = append(raw, 0, 0)
		want := string(utf16.Decode(units))
		if got := decodeUTF16Z(raw); got != want {
			t.Fatalf("decodeUTF16Z(%#v) = %q, want %q", units, got, want)
		}
	}
	if got := decodeUTF16Z([]byte{0x3D, 0xD8, 0x00, 0x00}); got != string(utf8.RuneError) {
		t.Fatalf("unpaired high surrogate before NUL = %q", got)
	}
	if got := decodeUTF16Z([]byte{0}); got != "" {
		t.Fatalf("single-byte buffer = %q", got)
	}
}

func TestDIBRoundTrip(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	src.SetNRGBA(0, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	src.SetNRGBA(1, 1, color.NRGBA{R: 40, G: 50, B: 60, A: 255})
	src.SetNRGBA(2, 1, color.NRGBA{R: 70, G: 80, B: 90, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	dib, err := pngToDIB(buf.Bytes())
	if err != nil {
		t.Fatalf("pngToDIB: %v", err)
	}
	encoded, err := dibToPNG(dib)
	if err != nil {
		t.Fatalf("dibToPNG: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			want := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestDIBBitfieldsAndTopDown(t *testing.T) {
	// 1x1 32bpp top-down BI_BITFIELDS: BGRA byte order with standard masks.
	header := make([]byte, 52)
	put := func(off int, v uint32) {
		header[off] = byte(v)
		header[off+1] = byte(v >> 8)
		header[off+2] = byte(v >> 16)
		header[off+3] = byte(v >> 24)
	}
	put(0, 40)
	put(4, 1)
	put(8, uint32(0xffffffff)) // -1: top-down
	header[12], header[13] = 1, 0
	header[14], header[15] = 32, 0
	put(16, biBitfields)
	put(40, 0x00ff0000)
	put(44, 0x0000ff00)
	put(48, 0x000000ff)
	data := append(header, 0x01, 0x02, 0x03, 0xff)
	encoded, err := dibToPNG(data)
	if err != nil {
		t.Fatalf("dibToPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	got := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	if got != (color.NRGBA{R: 3, G: 2, B: 1, A: 255}) {
		t.Fatalf("pixel = %+v", got)
	}
}

func TestTextClipboardRoundTripWhenClipboardIsTextOnly(t *testing.T) {
	previous, empty := snapshotTextOnlyClipboard(t)
	defer restoreTextClipboard(t, previous, empty)

	const sentinel = "EcoPaste clipboard round trip ✓"
	if err := WritePasteboard(WriteContent{Text: sentinel}); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := ReadPasteboard()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got.Text != sentinel {
		t.Fatalf("text = %q, want %q", got.Text, sentinel)
	}
}

func TestRichTextClipboardRoundTripWhenClipboardIsTextOnly(t *testing.T) {
	previous, empty := snapshotTextOnlyClipboard(t)
	defer restoreTextClipboard(t, previous, empty)

	content := WriteContent{
		Text: "plain fallback",
		HTML: "<b>plain fallback</b>",
		RTF:  `{\rtf1\ansi plain fallback}`,
	}
	if err := WritePasteboard(content); err != nil {
		t.Fatalf("write rich text: %v", err)
	}
	got, err := ReadPasteboard()
	if err != nil {
		t.Fatalf("read rich text: %v", err)
	}
	if got.Text != content.Text || got.HTML != content.HTML || got.RTF != content.RTF {
		t.Fatalf("rich text = %+v, want %+v", got, content)
	}
}

func TestImageAndFilesClipboardRoundTripWhenClipboardIsTextOnly(t *testing.T) {
	previous, empty := snapshotTextOnlyClipboard(t)
	defer restoreTextClipboard(t, previous, empty)

	var encoded bytes.Buffer
	source := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	source.SetNRGBA(1, 1, color.NRGBA{R: 12, G: 34, B: 56, A: 255})
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	if err := WritePasteboard(WriteContent{ImagePNG: encoded.Bytes()}); err != nil {
		t.Fatalf("write image: %v", err)
	}
	got, err := ReadPasteboard()
	if err != nil {
		t.Fatalf("read image: %v", err)
	}
	if !bytes.Equal(got.PNG, encoded.Bytes()) {
		t.Fatalf("image = %d bytes, want %d bytes", len(got.PNG), encoded.Len())
	}
	files := []string{`C:\notes\a.txt`, `C:\文档\报告.docx`}
	if err := WritePasteboard(WriteContent{Files: files}); err != nil {
		t.Fatalf("write files: %v", err)
	}
	got, err = ReadPasteboard()
	if err != nil {
		t.Fatalf("read files: %v", err)
	}
	if !slices.Equal(got.Files, files) {
		t.Fatalf("files = %q, want %q", got.Files, files)
	}
}

// TestWithClipboardOpenKeepsOwnerThreadAndReleasesClipboard verifies the
// invariant behind issue #1535: the goroutine must stay on the thread that
// opened the clipboard across scheduling points, otherwise CloseClipboard
// fails and the clipboard stays locked for other applications.
func TestWithClipboardOpenKeepsOwnerThreadAndReleasesClipboard(t *testing.T) {
	previous := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(previous)
	stop := make(chan struct{})
	var busy sync.WaitGroup
	for range 3 {
		busy.Add(1)
		go func() {
			defer busy.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
	defer func() {
		close(stop)
		busy.Wait()
	}()

	err := withClipboardOpen(func() error {
		owner := currentThreadID()
		sleep := kernel32.NewProc("Sleep")
		for range 40 {
			// A slow Win32 syscall while the clipboard is open resembles
			// snapshotting large image or file-list representations; the
			// scheduler may hand the goroutine to another M when it returns.
			sleep.Call(2)
			if got := currentThreadID(); got != owner {
				t.Fatalf("clipboard owner thread changed from %d to %d", owner, got)
			}
		}
		return nil
	})
	if err != nil {
		t.Skipf("clipboard unavailable: %v", err)
	}
	if err := withClipboardOpen(func() error { return nil }); err != nil {
		t.Fatalf("clipboard still locked after being closed on its owner thread: %v", err)
	}
}

func currentThreadID() uint32 {
	id, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
	return uint32(id)
}

// snapshotTextOnlyClipboard captures the current clipboard text and skips the
// test when the clipboard holds non-text content, so live round trips never
// discard another application's rich clipboard data.
func snapshotTextOnlyClipboard(t *testing.T) (previous string, empty bool) {
	t.Helper()
	empty = true
	textOnly := true
	err := withClipboardOpen(func() error {
		for format, _, _ := enumClipboard.Call(0); format != 0; format, _, _ = enumClipboard.Call(format) {
			empty = false
			switch format {
			case cfText, 7, cfUnicodeText, 16: // text, OEM text, Unicode text, locale
			default:
				textOnly = false
			}
		}
		if raw, ok := clipboardBytes(cfUnicodeText); ok {
			previous = decodeUTF16Z(raw)
		}
		return nil
	})
	if err != nil {
		t.Skipf("clipboard unavailable: %v", err)
	}
	if !empty && !textOnly {
		t.Skip("clipboard holds non-text content; skip live round trip")
	}
	return previous, empty
}

func restoreTextClipboard(t *testing.T, previous string, empty bool) {
	t.Helper()
	if !empty {
		if err := WritePasteboard(WriteContent{Text: previous}); err != nil {
			t.Errorf("restore clipboard: %v", err)
		}
		return
	}
	if err := withClipboardOpen(func() error {
		if ok, _, err := emptyClipboard.Call(); ok == 0 {
			return fmt.Errorf("empty clipboard: %w", err)
		}
		return nil
	}); err != nil {
		t.Errorf("clear clipboard: %v", err)
	}
}

func TestForegroundApp(t *testing.T) {
	_, _ = ForegroundApp()
}
