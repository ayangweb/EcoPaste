//go:build darwin

package macos

import (
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// The reference preserves the per-line construction so the replacement can be
// checked against AppKit's complete attribute runs, including newline styling.
func referenceFilePreviewText(text string) objc.ID {
	lines := strings.Split(text, "\n")
	paragraph := previewParagraphStyle()
	result := objc.ID(class("NSMutableAttributedString")).Send(sel("alloc")).
		Send(sel("initWithString:"), nsString(""))
	for index, line := range lines {
		body := line
		if index < len(lines)-1 {
			body += "\n"
		}
		if body == "" {
			continue
		}
		font := systemFont(previewTextFontSize)
		color := objc.ID(classNSColor).Send(sel("labelColor"))
		if isPreviewPathLine(line) {
			font = systemFont(previewMetaFontSize)
			color = objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
		}
		attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
		attributes.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
		attributes.Send(sel("setObject:forKey:"), color, nsString("NSColor"))
		attributes.Send(sel("setObject:forKey:"), paragraph, nsString("NSParagraphStyle"))
		piece := objc.ID(class("NSAttributedString")).Send(sel("alloc")).
			Send(sel("initWithString:attributes:"), nsString(body), attributes)
		result.Send(sel("appendAttributedString:"), piece)
		piece.Send(sel("release"))
	}
	paragraph.Send(sel("release"))
	return result
}

func applyReferenceFilePreviewText(panel *Panel, text string) {
	result := referenceFilePreviewText(text)
	if storage := panel.previewText.Send(sel("textStorage")); storage != 0 {
		storage.Send(sel("setAttributedString:"), result)
	}
	result.Send(sel("release"))
	panel.previewText.Send(sel("scrollRangeToVisible:"), NSRange{})
}

func assertFilePreviewText(t *testing.T, got objc.ID, text string) {
	t.Helper()
	want := referenceFilePreviewText(text)
	defer want.Send(sel("release"))
	if !objc.Send[bool](got, sel("isEqualToAttributedString:"), want) {
		t.Error("file preview differs from the per-line reference")
	}
	if !objc.Send[bool](got.Send(sel("string")), sel("isEqualToString:"), nsString(text)) {
		t.Error("file preview changed its text or line breaks")
	}
	length := uint64(objc.Send[uint](got, sel("length")))
	if expected := uint64(len(utf16.Encode([]rune(text)))); length != expected {
		t.Errorf("UTF-16 length = %d, want %d", length, expected)
		return
	}
	for index := uint64(0); index < length; index++ {
		actual := got.Send(sel("attributesAtIndex:effectiveRange:"), index, objc.ID(0))
		expected := want.Send(sel("attributesAtIndex:effectiveRange:"), index, objc.ID(0))
		if !objc.Send[bool](actual, sel("isEqual:"), expected) {
			t.Errorf("attributes differ at UTF-16 offset %d", index)
		}
	}
}

func TestFilePreviewTextPreservesAttributedRuns(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"empty lines", "\n\n"},
		{"headline only", "report.pdf · PDF · 2.4 MB"},
		{"path only", "/Users/demo/report.pdf"},
		{"one file", "report.pdf · PDF · 2.4 MB\n/Users/demo/report.pdf"},
		{"multiple files", "first.txt\n/tmp/first.txt\n\nsecond.txt\n~/Documents/second.txt"},
		{"unicode", "文件😀.txt · 文本\n /tmp/中文😀.txt\n\n图片🖼️.png\n~/桌面/图片🖼️.png"},
		{"leading and trailing empty lines", "\n\nfile.txt\n/tmp/file.txt\n\n"},
		{"trailing path newline", "/tmp/file.txt\n"},
		{"carriage return", "file.txt\r\n  /tmp/😀.txt\r\n"},
		{"nul", "file\x00.txt\n/tmp/file\x00.txt\n\n"},
		{"unicode whitespace", "文件\n\u2003~/桌面/文件.txt\u2003\n\t\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				view := objc.ID(class("NSTextView")).Send(sel("new"))
				defer view.Send(sel("release"))
				panel := &Panel{previewText: view}
				panel.setFilePreviewText(test.text)
				assertFilePreviewText(t, view.Send(sel("textStorage")), test.text)
			})
		})
	}
}

func TestFilePreviewTextPreservesSelectionAndScrollReset(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()
		panel.cx = previewTestEmitter(func(string, any) {})
		seed := strings.Repeat("file.txt\n/tmp/file.txt\n\n", 64)
		next := strings.Repeat("文件😀.txt\n/tmp/文件😀.txt\n\n", 32)
		clip := panel.previewScroll.Send(sel("contentView"))
		prepare := func() float64 {
			panel.setPreview(presentation.PreviewContent{Active: true, Kind: "files", Text: seed})
			panel.previewText.Send(sel("setSelectedRange:"), NSRange{Location: 12, Length: 4})
			panel.previewText.Send(sel("scrollRangeToVisible:"), NSRange{Location: uint64(len(seed) - 1)})
			return bounds(clip).Origin.Y
		}
		if prepare() <= 0 {
			t.Error("fixture did not scroll away from the start")
			return
		}
		applyReferenceFilePreviewText(panel, next)
		expectedSelection := objc.Send[NSRange](panel.previewText, sel("selectedRange"))
		expectedOrigin := bounds(clip).Origin
		if prepare() <= expectedOrigin.Y {
			t.Error("fixture did not restore the scroll position before the second update")
			return
		}
		panel.setFilePreviewText(next)
		if selected := objc.Send[NSRange](panel.previewText, sel("selectedRange")); selected != expectedSelection {
			t.Errorf("selection = %+v, want %+v", selected, expectedSelection)
		}
		if origin := bounds(clip).Origin; origin != expectedOrigin {
			t.Errorf("scroll origin = %+v, want %+v", origin, expectedOrigin)
		}
		assertFilePreviewText(t, panel.previewText.Send(sel("textStorage")), next)
	})
}
