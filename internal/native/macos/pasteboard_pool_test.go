//go:build darwin

package macos

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

func withPrivatePasteboard(t *testing.T, run func(objc.ID, func())) {
	t.Helper()
	apple.WithAutoreleasePool(func() {
		board := objc.ID(class("NSPasteboard")).Send(sel("pasteboardWithUniqueName"))
		board.Send(sel("retain"))
		defer board.Send(sel("release"))
		defer board.Send(sel("releaseGlobally"))
		fixture := newAutoreleaseFixture(t, false)
		fixture.object.Send(sel("release"))
		var temporary *autoreleaseFixture
		withNativeGetter(t, class("NSPasteboard"), "generalPasteboard", true,
			func(objc.ID, objc.SEL) objc.ID {
				temporary = newAutoreleaseFixture(t, true)
				return board
			}, func() {
				run(board, func() { assertAutoreleaseDrained(t, temporary) })
			})
	})
}

func TestPasteboardPoolsPreservePrivateRoundTrips(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	imageBytes := encoded.Bytes()
	files := []string{filepath.Join(t.TempDir(), "pool test 文件.txt"), filepath.Join(t.TempDir(), "second.txt")}
	for _, test := range []struct {
		name    string
		content WriteContent
		want    Reading
	}{
		{name: "plain", content: WriteContent{Text: "plain 文本"}, want: Reading{Text: "plain 文本"}},
		{name: "rich", content: WriteContent{Text: "fallback", HTML: "<b>fallback</b>", RTF: `{\rtf1\ansi fallback}`},
			want: Reading{Text: "fallback", HTML: "<b>fallback</b>", RTF: `{\rtf1\ansi fallback}`}},
		{name: "png", content: WriteContent{ImagePNG: imageBytes}, want: Reading{PNG: imageBytes}},
		{name: "files", content: WriteContent{Files: files}, want: Reading{Files: files}},
		{name: "combined", content: WriteContent{
			Text: "combined fallback", HTML: "<b>combined fallback</b>", RTF: `{\rtf1 combined fallback}`,
			ImagePNG: imageBytes, Files: files,
		}, want: Reading{
			Text: "combined fallback", HTML: "<b>combined fallback</b>", RTF: `{\rtf1 combined fallback}`,
			PNG: imageBytes, Files: files,
		}},
		{name: "empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			withPrivatePasteboard(t, func(board objc.ID, drained func()) {
				if err := WritePasteboard(test.content); err != nil {
					t.Fatal(err)
				}
				drained()
				count := PasteboardChangeCount()
				drained()
				if want := objc.Send[int](board, sel("changeCount")); count != want {
					t.Errorf("change count = %d, want %d", count, want)
				}
				got, err := ReadPasteboard()
				if err != nil {
					t.Fatal(err)
				}
				drained()
				board.Send(sel("clearContents"))
				if !reflect.DeepEqual(got, test.want) {
					t.Errorf("returned snapshot changed after its native resources were released: got %+v, want %+v", got, test.want)
				}
			})
		})
	}
}

func TestPasteboardCombinedPreservesFilenameList(t *testing.T) {
	files := []string{
		filepath.Join(t.TempDir(), "combined file 文件.txt"),
		filepath.Join(t.TempDir(), "second.txt"),
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	withPrivatePasteboard(t, func(board objc.ID, drained func()) {
		if err := WritePasteboard(WriteContent{
			Text: "combined", HTML: "<b>combined</b>", RTF: `{\rtf1 combined}`,
			ImagePNG: encoded.Bytes(), Files: files,
		}); err != nil {
			t.Fatal(err)
		}
		drained()
		if names := filenameList(t, board); !reflect.DeepEqual(names, files) {
			t.Errorf("filename list = %v, want %v", names, files)
		}
	})
}

func TestPasteboardPoolPreservesTIFFFallback(t *testing.T) {
	withPrivatePasteboard(t, func(board objc.ID, drained func()) {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
			t.Fatal(err)
		}
		nativeImage := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithData:"), nsData(encoded.Bytes()))
		if nativeImage == 0 {
			t.Fatal("could not create fixture image")
		}
		defer nativeImage.Send(sel("release"))
		board.Send(sel("setData:forType:"), nativeImage.Send(sel("TIFFRepresentation")), nsString(TypeTIFF))
		got, err := ReadPasteboard()
		if err != nil {
			t.Fatal(err)
		}
		drained()
		board.Send(sel("clearContents"))
		decoded, err := png.Decode(bytes.NewReader(got.PNG))
		if err != nil {
			t.Fatalf("returned TIFF fallback is not PNG: %v", err)
		}
		if got, want := decoded.Bounds().Size(), (image.Point{X: 2, Y: 3}); got != want {
			t.Errorf("fallback size = %v, want %v", got, want)
		}
	})
}

func TestPasteboardPoolDrainsAfterWriteFailure(t *testing.T) {
	for _, content := range []WriteContent{{Files: []string{"/tmp/ecopaste-pool-test"}}, {Text: "fallback", HTML: "<b>fallback</b>"}} {
		withPrivatePasteboard(t, func(board objc.ID, drained func()) {
			withNativeGetter(t, board.Class(), "writeObjects:", false,
				func(objc.ID, objc.SEL, objc.ID) bool { return false }, func() {
					if err := WritePasteboard(content); err == nil {
						t.Error("writeObjects failure was lost")
					}
					drained()
				})
		})
	}
}
