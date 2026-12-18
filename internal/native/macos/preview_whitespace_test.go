//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPreviewWhitespacePreservesSelectedText(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		board := objc.ID(class("NSPasteboard")).Send(sel("pasteboardWithUniqueName"))
		defer board.Send(sel("releaseGlobally"))
		for _, text := range []string{" ", "\t", "\n", "\r\n", " \t\n\r\v\f", "\u00a0\u3000"} {
			title := presentation.VisibleWhitespace(text)
			panel.setPreview(presentation.PreviewContent{Active: true, Kind: "text", Title: title, Text: text})
			if got := goString(panel.previewTitle.Send(sel("stringValue"))); got != title {
				t.Errorf("preview title = %q, want %q", got, title)
			}
			if got := goString(panel.previewText.Send(sel("string"))); got != text {
				t.Errorf("preview changed %q into %q", text, got)
			}
			storage := panel.previewText.Send(sel("textStorage"))
			panel.previewText.Send(sel("window")).Send(sel("makeFirstResponder:"), panel.previewText)
			panel.previewText.Send(sel("setSelectedRange:"), NSRange{Length: send[uint64](storage, sel("length"))})
			board.Send(sel("clearContents"))
			types := panel.previewText.Send(sel("writablePasteboardTypes"))
			if !send[bool](panel.previewText, sel("writeSelectionToPasteboard:types:"), board, types) {
				t.Errorf("could not copy preview selection for %q", text)
			}
			if got := boardString(board, TypeString); got != text {
				t.Errorf("selection copy changed %q into %q", text, got)
			}
		}

		for _, content := range []presentation.PreviewContent{
			{Active: true, Kind: "text", Text: " normal \ttext\n"},
			{Active: true, Kind: "text", Text: `\n\t`},
			{Active: true, Kind: "text", Text: "fallback", RichText: "<b>ordinary</b>", RichFormat: "html"},
			{Active: true, Kind: "text"},
		} {
			panel.setPreview(content)
			if got := goString(panel.previewTitle.Send(sel("stringValue"))); got != content.Title {
				t.Errorf("whitespace title leaked into ordinary preview %q", content.Text)
			}
		}
	})
}
