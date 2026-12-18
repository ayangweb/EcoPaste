//go:build darwin

package macos

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPreviewWhitespaceLabelsRenderInBothAppearances(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		window := panel.preview.Send(sel("window"))
		for _, theme := range []struct{ name, appearance string }{
			{"light", "NSAppearanceNameAqua"}, {"dark", "NSAppearanceNameDarkAqua"},
		} {
			window.Send(sel("setAppearance:"), namedAppearance(theme.appearance))
			for _, content := range []struct{ name, text string }{
				{"space", " "}, {"tab", "\t"}, {"newline", "\n"},
				{"crlf", "\r\n"}, {"mixed", " \t\n\r\v\f"},
				{"unicode", "\u00a0\u3000"},
			} {
				title := presentation.VisibleWhitespace(content.text)
				panel.setPreview(presentation.PreviewContent{
					Active: true, Kind: "text", Title: title, Text: content.text, Meta: "Text",
				})
				name := theme.name + "-" + content.name
				if imageInk(whitespacePreviewBitmap(t, panel.previewTitle, name+"-title")).Empty() {
					t.Errorf("%s: preview title has no visible whitespace label", name)
				}
				if got := goString(panel.previewText.Send(sel("string"))); got != content.text {
					t.Errorf("%s: preview changed the original text", name)
				}
				if os.Getenv("ECOPASTE_WHITESPACE_SNAPSHOTS") != "" {
					whitespacePreviewBitmap(t, window.Send(sel("contentView")), name+"-preview")
				}
			}
		}
	})
}

func TestPreviewLongWhitespaceRemainsScrollable(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		text := strings.Repeat(" \t\r\n", 120)
		panel.setPreview(presentation.PreviewContent{
			Active: true, Kind: "text", Title: presentation.VisibleWhitespace(text[:256]), Text: text,
		})
		view := panel.previewText
		layout := view.Send(sel("layoutManager"))
		layout.Send(sel("ensureLayoutForTextContainer:"), view.Send(sel("textContainer")))
		viewport := bounds(panel.previewScroll.Send(sel("contentView")))
		if document := bounds(view); document.Size.Height <= viewport.Size.Height {
			t.Errorf("long whitespace document height %.1f does not exceed viewport %.1f", document.Size.Height, viewport.Size.Height)
		}
		if height := bounds(panel.preview).Size.Height; height > previewMaxHeight {
			t.Errorf("long whitespace preview height %.1f exceeds %.1f", height, previewMaxHeight)
		}
		if imageInk(whitespacePreviewBitmap(t, panel.previewTitle, "long-whitespace-title")).Empty() {
			t.Error("long whitespace preview lost its visible title")
		}
		view.Send(sel("scrollRangeToVisible:"), NSRange{Location: uint64(len(text) - 1), Length: 1})
		if visible := send[CGRect](view, sel("visibleRect")); visible.Origin.Y <= 0 {
			t.Errorf("long whitespace did not scroll to its final character: %+v", visible)
		}
		panel.setPreview(presentation.PreviewContent{Active: true, Kind: "text", Title: "Text preview", Text: "ordinary text"})
		if got := goString(panel.previewTitle.Send(sel("stringValue"))); got != "Text preview" {
			t.Errorf("ordinary preview retained a whitespace title: %q", got)
		}
		if got := goString(view.Send(sel("string"))); got != "ordinary text" {
			t.Errorf("ordinary preview retained whitespace content: %q", got)
		}
		if visible := send[CGRect](view, sel("visibleRect")); visible.Origin.Y != 0 {
			t.Errorf("ordinary preview retained the previous scroll position: %+v", visible)
		}
	})
}

func whitespacePreviewBitmap(t *testing.T, view objc.ID, name string) image.Image {
	t.Helper()
	view.Send(sel("setNeedsDisplay:"), true)
	view.Send(sel("displayIfNeeded"))
	rect := bounds(view)
	bitmap := view.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
	view.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
	data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
		objc.ID(class("NSDictionary")).Send(sel("dictionary")))
	encoded := dataBytes(data)
	decoded, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("decode %s native preview: %v", name, err)
	}
	if directory := os.Getenv("ECOPASTE_WHITESPACE_SNAPSHOTS"); directory != "" {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, name+".png"), encoded, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return decoded
}
