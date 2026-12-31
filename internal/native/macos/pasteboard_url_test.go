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
)

func TestReadPasteboardCapturesURLOnlyRepresentations(t *testing.T) {
	const (
		firstURL  = "https://github.com/ayangweb/EcoPaste"
		secondURL = "https://nsgo.dev/"
		htmlLink  = `<a href="https://github.com/ayangweb/EcoPaste">EcoPaste</a>`
	)

	for _, test := range []struct {
		name  string
		write func(board objc.ID)
		want  Reading
	}{
		{
			name: "NSURL writeObjects",
			write: func(board objc.ID) {
				u := objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(firstURL))
				arr := objc.ID(class("NSMutableArray")).Send(sel("array"))
				arr.Send(sel("addObject:"), u)
				board.Send(sel("clearContents"))
				board.Send(sel("writeObjects:"), arr)
			},
			want: Reading{Text: firstURL},
		},
		{
			name: "public.url string only",
			write: func(board objc.ID) {
				board.Send(sel("clearContents"))
				board.Send(sel("setString:forType:"), nsString(firstURL), nsString(TypeURL))
			},
			want: Reading{Text: firstURL},
		},
		{
			name: "multiple NSURL items",
			write: func(board objc.ID) {
				arr := objc.ID(class("NSMutableArray")).Send(sel("array"))
				arr.Send(sel("addObject:"), objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(firstURL)))
				arr.Send(sel("addObject:"), objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(secondURL)))
				board.Send(sel("clearContents"))
				board.Send(sel("writeObjects:"), arr)
			},
			want: Reading{Text: firstURL + "\n" + secondURL},
		},
		{
			name: "HTML with public.url and no plain text",
			write: func(board objc.ID) {
				item := objc.ID(class("NSPasteboardItem")).Send(sel("new"))
				defer item.Send(sel("release"))
				item.Send(sel("setString:forType:"), nsString(htmlLink), nsString(TypeHTML))
				item.Send(sel("setString:forType:"), nsString(firstURL), nsString(TypeURL))
				arr := objc.ID(class("NSMutableArray")).Send(sel("array"))
				arr.Send(sel("addObject:"), item)
				board.Send(sel("clearContents"))
				board.Send(sel("writeObjects:"), arr)
			},
			want: Reading{Text: firstURL, HTML: htmlLink},
		},
		{
			name: "WebURLsWithTitlesPboardType only",
			write: func(board objc.ID) {
				urls := objc.ID(class("NSMutableArray")).Send(sel("array"))
				urls.Send(sel("addObject:"), nsString(firstURL))
				urls.Send(sel("addObject:"), nsString("   "))
				urls.Send(sel("addObject:"), nsString(secondURL))
				titles := objc.ID(class("NSMutableArray")).Send(sel("array"))
				titles.Send(sel("addObject:"), nsString("EcoPaste"))
				titles.Send(sel("addObject:"), nsString("Blank"))
				titles.Send(sel("addObject:"), nsString("NSGo"))
				pair := objc.ID(class("NSMutableArray")).Send(sel("array"))
				pair.Send(sel("addObject:"), urls)
				pair.Send(sel("addObject:"), titles)
				types := objc.ID(class("NSMutableArray")).Send(sel("array"))
				types.Send(sel("addObject:"), nsString(typeWebURLsWithTitles))
				board.Send(sel("declareTypes:owner:"), types, objc.ID(0))
				board.Send(sel("setPropertyList:forType:"), pair, nsString(typeWebURLsWithTitles))
			},
			want: Reading{Text: firstURL + "\n" + secondURL},
		},
		{
			name: "Apple URL pasteboard type only",
			write: func(board objc.ID) {
				types := objc.ID(class("NSMutableArray")).Send(sel("array"))
				types.Send(sel("addObject:"), nsString(typeAppleURL))
				board.Send(sel("declareTypes:owner:"), types, objc.ID(0))
				u := objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(firstURL))
				u.Send(sel("writeToPasteboard:"), board)
			},
			want: Reading{Text: firstURL},
		},
		{
			name: "Apple URL pasteboard type with relative and base URL",
			write: func(board objc.ID) {
				types := objc.ID(class("NSMutableArray")).Send(sel("array"))
				types.Send(sel("addObject:"), nsString(typeAppleURL))
				board.Send(sel("declareTypes:owner:"), types, objc.ID(0))
				pair := objc.ID(class("NSMutableArray")).Send(sel("array"))
				pair.Send(sel("addObject:"), nsString("/ayangweb/EcoPaste"))
				pair.Send(sel("addObject:"), nsString("https://github.com"))
				board.Send(sel("setPropertyList:forType:"), pair, nsString(typeAppleURL))
			},
			want: Reading{Text: firstURL},
		},
		{
			name: "empty public.url ignored",
			write: func(board objc.ID) {
				board.Send(sel("clearContents"))
				board.Send(sel("setString:forType:"), nsString(""), nsString(TypeURL))
			},
			want: Reading{},
		},
		{
			name: "whitespace public.url ignored",
			write: func(board objc.ID) {
				board.Send(sel("clearContents"))
				board.Send(sel("setString:forType:"), nsString("   \t\n  "), nsString(TypeURL))
			},
			want: Reading{},
		},
		{
			name: "whitespace public.url falls back to Apple URL pasteboard type",
			write: func(board objc.ID) {
				types := objc.ID(class("NSMutableArray")).Send(sel("array"))
				types.Send(sel("addObject:"), nsString(TypeURL))
				types.Send(sel("addObject:"), nsString(typeAppleURL))
				board.Send(sel("declareTypes:owner:"), types, objc.ID(0))
				board.Send(sel("setString:forType:"), nsString("   \t\n  "), nsString(TypeURL))
				pair := objc.ID(class("NSMutableArray")).Send(sel("array"))
				pair.Send(sel("addObject:"), nsString(firstURL))
				pair.Send(sel("addObject:"), nsString(""))
				board.Send(sel("setPropertyList:forType:"), pair, nsString(typeAppleURL))
			},
			want: Reading{Text: firstURL},
		},
		{
			name: "Apple URL pasteboard type without scheme ignored",
			write: func(board objc.ID) {
				types := objc.ID(class("NSMutableArray")).Send(sel("array"))
				types.Send(sel("addObject:"), nsString(typeAppleURL))
				board.Send(sel("declareTypes:owner:"), types, objc.ID(0))
				pair := objc.ID(class("NSMutableArray")).Send(sel("array"))
				pair.Send(sel("addObject:"), nsString("relative/path"))
				pair.Send(sel("addObject:"), nsString(""))
				board.Send(sel("setPropertyList:forType:"), pair, nsString(typeAppleURL))
			},
			want: Reading{},
		},
		{
			name: "Apple URL pasteboard type file URL ignored without file representation",
			write: func(board objc.ID) {
				types := objc.ID(class("NSMutableArray")).Send(sel("array"))
				types.Send(sel("addObject:"), nsString(typeAppleURL))
				board.Send(sel("declareTypes:owner:"), types, objc.ID(0))
				u := objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString("/tmp"))
				u.Send(sel("writeToPasteboard:"), board)
			},
			want: Reading{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			withPrivatePasteboard(t, func(board objc.ID, drained func()) {
				test.write(board)
				got, err := ReadPasteboard()
				if err != nil {
					t.Fatal(err)
				}
				drained()
				board.Send(sel("clearContents"))
				if !reflect.DeepEqual(got, test.want) {
					t.Errorf("ReadPasteboard() = %+v, want %+v", got, test.want)
				}
			})
		})
	}
}

func TestReadPasteboardURLFallbackPreservesPrimaryRepresentations(t *testing.T) {
	const link = "https://github.com/ayangweb/EcoPaste"

	t.Run("plain text takes precedence over public.url", func(t *testing.T) {
		withPrivatePasteboard(t, func(board objc.ID, drained func()) {
			item := objc.ID(class("NSPasteboardItem")).Send(sel("new"))
			defer item.Send(sel("release"))
			item.Send(sel("setString:forType:"), nsString("EcoPaste"), nsString(TypeString))
			item.Send(sel("setString:forType:"), nsString(link), nsString(TypeURL))
			arr := objc.ID(class("NSMutableArray")).Send(sel("array"))
			arr.Send(sel("addObject:"), item)
			board.Send(sel("clearContents"))
			board.Send(sel("writeObjects:"), arr)

			got, err := ReadPasteboard()
			if err != nil {
				t.Fatal(err)
			}
			drained()
			if want := (Reading{Text: "EcoPaste"}); !reflect.DeepEqual(got, want) {
				t.Errorf("ReadPasteboard() = %+v, want %+v", got, want)
			}
		})
	})

	t.Run("image snapshot does not synthesize text from public.url", func(t *testing.T) {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		imageBytes := encoded.Bytes()
		withPrivatePasteboard(t, func(board objc.ID, drained func()) {
			item := objc.ID(class("NSPasteboardItem")).Send(sel("new"))
			defer item.Send(sel("release"))
			item.Send(sel("setData:forType:"), nsData(imageBytes), nsString(TypePNG))
			item.Send(sel("setString:forType:"), nsString(link), nsString(TypeURL))
			arr := objc.ID(class("NSMutableArray")).Send(sel("array"))
			arr.Send(sel("addObject:"), item)
			board.Send(sel("clearContents"))
			board.Send(sel("writeObjects:"), arr)

			got, err := ReadPasteboard()
			if err != nil {
				t.Fatal(err)
			}
			drained()
			if want := (Reading{PNG: imageBytes}); !reflect.DeepEqual(got, want) {
				t.Errorf("ReadPasteboard() = %+v, want %+v", got, want)
			}
		})
	})

	t.Run("file snapshot does not synthesize text from public.url", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "sample.txt")
		fileURL := objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString(file))
		fileURLStr := goString(fileURL.Send(sel("absoluteString")))
		withPrivatePasteboard(t, func(board objc.ID, drained func()) {
			item := objc.ID(class("NSPasteboardItem")).Send(sel("new"))
			defer item.Send(sel("release"))
			item.Send(sel("setString:forType:"), nsString(fileURLStr), nsString(TypeFileURL))
			item.Send(sel("setString:forType:"), nsString(link), nsString(TypeURL))
			arr := objc.ID(class("NSMutableArray")).Send(sel("array"))
			arr.Send(sel("addObject:"), item)
			board.Send(sel("clearContents"))
			board.Send(sel("writeObjects:"), arr)

			got, err := ReadPasteboard()
			if err != nil {
				t.Fatal(err)
			}
			drained()
			if want := (Reading{Files: []string{file}}); !reflect.DeepEqual(got, want) {
				t.Errorf("ReadPasteboard() = %+v, want %+v", got, want)
			}
		})
	})
}
