//go:build darwin

package macos

import (
	"math"
	"strings"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

const previewHTMLStyle = `<style>
body { font-family: -apple-system, BlinkMacSystemFont, "Helvetica Neue", sans-serif; font-size: 13px; line-height: 1.55; }
code, pre { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
</style>`

func attributedPreview(text, format string) objc.ID {
	if text == "" {
		return 0
	}
	switch format {
	case "html":
		return htmlPreview(text)
	case "rtf":
		data := nsData([]byte(text))
		return objc.ID(class("NSAttributedString")).Send(sel("alloc")).
			Send(sel("initWithRTF:documentAttributes:"), data, objc.ID(0)).
			Send(sel("autorelease"))
	default:
		return 0
	}
}

// htmlPreview imports clipboard HTML and then flattens the parts AppKit
// repeats at draw time. The importer already inserts list markers into the
// string, so leaving the paragraph text lists in place draws them twice.
func htmlPreview(text string) objc.ID {
	data := nsData([]byte(normalizePreviewHTML(styledPreviewHTML(text))))
	parsed := objc.ID(class("NSAttributedString")).Send(sel("alloc")).
		Send(sel("initWithHTML:documentAttributes:"), data, objc.ID(0))
	if parsed == 0 {
		return 0
	}
	result := parsed.Send(sel("mutableCopy"))
	parsed.Send(sel("release"))
	if result == 0 {
		return 0
	}
	full := NSRange{Length: uint64(send[uint](result, sel("length")))}
	if full.Length > 0 {
		flattenPreviewLists(result, full)
		applyPreviewDefaultColor(result, full)
		flattenPreviewLinks(result, full)
	}
	return result.Send(sel("autorelease"))
}

// styledPreviewHTML supplies native typography defaults only. Clipboard
// markup keeps its own inline families, sizes, emphasis and lists.
func styledPreviewHTML(text string) string {
	if end := indexHTMLHeadClose(text); end >= 0 {
		return text[:end] + previewHTMLStyle + text[end:]
	}
	return previewHTMLStyle + text
}

func indexHTMLHeadClose(text string) int {
	const closingTag = "</head>"
	for start := 0; start+len(closingTag) <= len(text); start++ {
		for offset := range closingTag {
			value := text[start+offset]
			if value >= 'A' && value <= 'Z' {
				value += 'a' - 'A'
			}
			if value != closingTag[offset] {
				break
			}
			if offset == len(closingTag)-1 {
				return start
			}
		}
	}
	return -1
}

// applyPreviewDefaultColor keeps explicit clipboard colors while making
// unstyled HTML readable in both light and dark appearances.
func applyPreviewDefaultColor(text objc.ID, full NSRange) {
	dark := previewUsesDarkAppearance()
	block := apple.NewBlock(func(_ objc.Block, value objc.ID, r NSRange, _ *bool) {
		if r.Length == 0 {
			return
		}
		if value == 0 || previewColorNeedsLabel(value, dark) {
			text.Send(sel("addAttribute:value:range:"), nsString("NSColor"),
				objc.ID(classNSColor).Send(sel("labelColor")), r)
		}
	})
	text.Send(sel("enumerateAttribute:inRange:options:usingBlock:"),
		nsString("NSColor"), full, uint64(0), objc.ID(block))
	block.Release()
}

func previewUsesDarkAppearance() bool {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	if app == 0 {
		return false
	}
	appearance := app.Send(sel("effectiveAppearance"))
	if appearance == 0 {
		return false
	}
	return strings.Contains(strings.ToLower(goString(appearance.Send(sel("name")))), "dark")
}

func previewColorNeedsLabel(color objc.ID, dark bool) bool {
	rgb := color.Send(sel("colorUsingColorSpaceName:"),
		nsString("NSCalibratedRGBColorSpace"))
	if rgb == 0 {
		return false
	}
	return previewInkNeedsLabel(
		send[float64](rgb, sel("redComponent")),
		send[float64](rgb, sel("greenComponent")),
		send[float64](rgb, sel("blueComponent")),
		dark,
	)
}

func previewInkNeedsLabel(red, green, blue float64, dark bool) bool {
	low := math.Min(red, math.Min(green, blue))
	high := math.Max(red, math.Max(green, blue))
	if high-low > 0.03 {
		return false
	}
	if dark {
		return high < 0.22
	}
	return low > 0.92
}

func flattenPreviewLists(text objc.ID, full NSRange) {
	block := apple.NewBlock(func(_ objc.Block, value objc.ID, r NSRange, _ *bool) {
		if value == 0 || r.Length == 0 {
			return
		}
		style := value.Send(sel("mutableCopy"))
		style.Send(sel("setTextLists:"), objc.ID(class("NSArray")).Send(sel("array")))
		style.Send(sel("setLineSpacing:"), 2.0)
		style.Send(sel("setParagraphSpacing:"), 6.0)
		text.Send(sel("addAttribute:value:range:"), nsString("NSParagraphStyle"), style, r)
		style.Send(sel("release"))
	})
	text.Send(sel("enumerateAttribute:inRange:options:usingBlock:"),
		nsString("NSParagraphStyle"), full, uint64(0), objc.ID(block))
	block.Release()
}

func flattenPreviewLinks(text objc.ID, full NSRange) {
	block := apple.NewBlock(func(_ objc.Block, value objc.ID, r NSRange, _ *bool) {
		if value == 0 || r.Length == 0 {
			return
		}
		text.Send(sel("addAttribute:value:range:"), nsString("NSColor"),
			objc.ID(classNSColor).Send(sel("linkColor")), r)
	})
	text.Send(sel("enumerateAttribute:inRange:options:usingBlock:"),
		nsString("NSLink"), full, uint64(0), objc.ID(block))
	block.Release()
}

// normalizePreviewHTML removes the paragraph wrappers the clipboard HTML
// routinely puts inside list items, so imported list items keep one
// paragraph style instead of nested styles with their own spacing.
func normalizePreviewHTML(text string) string {
	replacements := []struct{ old, new string }{
		{"<li><p>", "<li>"},
		{"</p></li>", "</li>"},
		{"<li><p ", "<li "},
	}
	for _, replacement := range replacements {
		text = strings.ReplaceAll(text, replacement.old, replacement.new)
	}
	return text
}
