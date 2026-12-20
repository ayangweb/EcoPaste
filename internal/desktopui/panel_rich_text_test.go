package desktopui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

const testRichInk = 0x1D1D1F

func richSpansText(spans []core.Span) string {
	var text strings.Builder
	for _, span := range spans {
		text.WriteString(span.Content)
	}
	return text.String()
}

func richSpanStyleAt(spans []core.Span, match string) (core.Style, bool) {
	full := richSpansText(spans)
	at := strings.Index(full, match)
	if at < 0 {
		return core.Style{}, false
	}
	offset := 0
	for _, span := range spans {
		end := offset + len(span.Content)
		if at >= offset && at < end {
			return span.Style, true
		}
		offset = end
	}
	return core.Style{}, true
}

func TestRichTextBuilderNormalizesWhitespaceAndTracksMultibyteTail(t *testing.T) {
	var builder richTextBuilder
	builder.write(" hello \n\tworld ", richTextStyle{}, false)
	builder.write("中文", richTextStyle{}, false)
	builder.lineBreak()
	builder.lineBreak()
	got := builder.finish()
	if len(got) != 1 || got[0].Text != "hello world 中文" {
		t.Fatalf("finish() = %+v, want one run %q", got, "hello world 中文")
	}
}

func TestRichPreviewSpansRendersHTMLFormatting(t *testing.T) {
	source := `<html><head><style>p { color: red; }</style></head><body>` +
		`<p>Hello <b>bold</b> <em>italic</em> <span style="color:#ff0000">red</span></p>` +
		`<ul><li>One</li><li>Two</li></ul></body></html>`
	spans := richPreviewSpans("html", source, false, core.RGB(testRichInk), core.RGB(0x007aff))
	if got := richSpansText(spans); got != "Hello bold italic red\n• One\n• Two" {
		t.Fatalf("html text = %q", got)
	}
	if style, ok := richSpanStyleAt(spans, "bold"); !ok || style.FontWeight != core.FontWeightBold {
		t.Fatalf("bold style = %+v, ok=%t", style, ok)
	}
	if style, ok := richSpanStyleAt(spans, "italic"); !ok || style.FontStyle != core.FontStyleItalic {
		t.Fatalf("italic style = %+v, ok=%t", style, ok)
	}
	if style, ok := richSpanStyleAt(spans, "red"); !ok || style.Color != core.RGB(0xff0000) {
		t.Fatalf("red style = %#x, ok=%t", style.Color, ok)
	}
	if style, ok := richSpanStyleAt(spans, "Hello"); !ok || style.FontWeight == core.FontWeightBold {
		t.Fatalf("plain style = %+v, ok=%t", style, ok)
	}
}

func TestRichPreviewSpansFiltersLowContrastInk(t *testing.T) {
	source := `<span style="color:#000000">black</span> <span style="color:#ffffff">white</span> ` +
		`<span style="color:#3366cc">blue</span>`
	light := richPreviewSpans("html", source, false, core.RGB(testRichInk), core.RGB(0x007aff))
	if style, _ := richSpanStyleAt(light, "black"); style.Color != core.RGB(0x000000) {
		t.Fatalf("light black ink = %#x, want kept", style.Color)
	}
	if style, _ := richSpanStyleAt(light, "white"); style.Color != 0 {
		t.Fatalf("light white ink = %#x, want inherited", style.Color)
	}
	if style, _ := richSpanStyleAt(light, "blue"); style.Color != core.RGB(0x3366cc) {
		t.Fatalf("light blue ink = %#x", style.Color)
	}
	dark := richPreviewSpans("html", source, true, core.RGB(0xf5f5f7), core.RGB(0x0a84ff))
	if style, _ := richSpanStyleAt(dark, "black"); style.Color != 0 {
		t.Fatalf("dark black ink = %#x, want inherited", style.Color)
	}
	if style, _ := richSpanStyleAt(dark, "white"); style.Color != core.RGB(0xffffff) {
		t.Fatalf("dark white ink = %#x, want kept", style.Color)
	}
	if style, _ := richSpanStyleAt(dark, "blue"); style.Color != core.RGB(0x3366cc) {
		t.Fatalf("dark blue ink = %#x", style.Color)
	}
}

func TestRichPreviewSpansKeepsLinksAndReadableHighlightBackgrounds(t *testing.T) {
	accent := core.RGB(0x007aff)
	link := richPreviewSpans("html", `<a href="https://example.com">link</a>`, false, core.RGB(testRichInk), accent)
	if style, _ := richSpanStyleAt(link, "link"); style.Color != accent {
		t.Fatalf("link ink = %#x, want accent %#x", style.Color, accent)
	}

	dark := richPreviewSpans(
		"html",
		`<span style="background-color:#ffffff;color:#000000">white bg</span>`,
		true, core.RGB(0xf5f5f7), accent,
	)
	style, _ := richSpanStyleAt(dark, "white bg")
	if style.Background != core.RGB(0xffffff) {
		t.Fatalf("background = %#x, want white kept", style.Background)
	}
	if style.Color != core.RGB(previewRichDarkInk) {
		t.Fatalf("white background ink = %#x, want dark ink", style.Color)
	}

	highlight := richPreviewSpans(
		"html",
		`<span style="background-color:#ffff00">marked</span>`,
		false, core.RGB(testRichInk), accent,
	)
	style, _ = richSpanStyleAt(highlight, "marked")
	if style.Background != core.RGB(0xffff00) || style.Color != 0 {
		t.Fatalf("light highlight style = %+v, want yellow background with inherited ink", style)
	}
	darkHighlight := richPreviewSpans(
		"html",
		`<span style="background-color:#ffff00">marked</span>`,
		true, core.RGB(0xf5f5f7), accent,
	)
	style, _ = richSpanStyleAt(darkHighlight, "marked")
	if style.Background != core.RGB(0xffff00) || style.Color != core.RGB(previewRichDarkInk) {
		t.Fatalf("dark highlight style = %+v, want yellow background with dark ink", style)
	}
}

func TestRichPreviewMarkHighlightAdaptsToAppearance(t *testing.T) {
	accent := core.RGB(0x007aff)
	light := richPreviewSpans("html", `<p>before <mark>key</mark></p>`, false, core.RGB(testRichInk), accent)
	style, ok := richSpanStyleAt(light, "key")
	if !ok || style.Background != core.RGB(highlightBackgroundLight) {
		t.Fatalf("light mark style = %+v, ok=%t, want light highlight background", style, ok)
	}

	dark := richPreviewSpans("html", `<p>before <mark>key</mark></p>`, true, core.RGB(0xf5f5f7), accent)
	style, ok = richSpanStyleAt(dark, "key")
	if !ok || style.Background != core.RGB(highlightBackgroundDark) || style.Color != core.RGB(previewRichDarkInk) {
		t.Fatalf("dark mark style = %+v, ok=%t, want dark highlight with dark ink", style, ok)
	}

	explicit := richPreviewSpans(
		"html",
		`<mark style="background-color:#336699">custom</mark>`,
		true, core.RGB(0xf5f5f7), accent,
	)
	style, ok = richSpanStyleAt(explicit, "custom")
	if !ok || style.Background != core.RGB(0x336699) {
		t.Fatalf("explicit mark background = %+v, ok=%t, want #336699 kept", style, ok)
	}
}

func TestRichPreviewSpansCachesResolvedRenderings(t *testing.T) {
	ink, accent := core.RGB(testRichInk), core.RGB(0x007aff)
	source := `<p>cached <b>rich</b> preview</p>`
	first, firstText := richPreviewSpansAndText("HTML", source, false, ink, accent)
	second, secondText := richPreviewSpansAndText("html", source, false, ink, accent)
	if len(first) == 0 || len(second) == 0 || &first[0] != &second[0] {
		t.Fatalf("repeated renderings did not reuse cached spans: %v vs %v", len(first), len(second))
	}
	if firstText != "cached rich preview" || secondText != firstText {
		t.Fatalf("cached preview text = %q / %q", firstText, secondText)
	}
	dark := richPreviewSpans("html", source, true, core.RGB(0xf5f5f7), accent)
	if len(dark) == 0 || &dark[0] == &first[0] {
		t.Fatal("dark appearance reused a light appearance cache entry")
	}
}

func TestRichPreviewSpansCacheEvictsOldEntries(t *testing.T) {
	ink, accent := core.RGB(testRichInk), core.RGB(0x007aff)
	first := richPreviewSpans("html", `<p>entry <b>0</b></p>`, false, ink, accent)
	for i := 1; i <= richPreviewSpanCacheEntries; i++ {
		source := fmt.Sprintf(`<p>entry <b>%d</b></p>`, i)
		richPreviewSpans("html", source, false, ink, accent)
	}
	again := richPreviewSpans("html", `<p>entry <b>0</b></p>`, false, ink, accent)
	if len(first) == 0 || len(again) == 0 || &first[0] == &again[0] {
		t.Fatal("oldest cache entry was not evicted after the cache filled")
	}
	if got := richSpansText(again); got != "entry 0" {
		t.Fatalf("evicted entry reparse = %q, want %q", got, "entry 0")
	}
}

func TestRichPreviewSpansRendersRTFFormatting(t *testing.T) {
	source := `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0 Arial;}}{\colortbl;\red255\green0\blue0;}` +
		`\pard Hello \b bold\b0\par \cf2 red \i italic\i0\par}`
	spans := richPreviewSpans("rtf", source, false, core.RGB(testRichInk), core.RGB(0x007aff))
	if got := richSpansText(spans); got != "Hello bold\nred italic" {
		t.Fatalf("rtf text = %q", got)
	}
	if style, ok := richSpanStyleAt(spans, "bold"); !ok || style.FontWeight != core.FontWeightBold {
		t.Fatalf("rtf bold style = %+v, ok=%t", style, ok)
	}
	if style, ok := richSpanStyleAt(spans, "italic"); !ok || style.FontStyle != core.FontStyleItalic {
		t.Fatalf("rtf italic style = %+v, ok=%t", style, ok)
	}
	if style, ok := richSpanStyleAt(spans, "red"); !ok || style.Color != core.RGB(0xff0000) {
		t.Fatalf("rtf red ink = %#x, ok=%t", style.Color, ok)
	}
}

func TestRichPreviewSpansDecodesRTFUnicodeAndCodePages(t *testing.T) {
	unicode := richPreviewSpans(
		"rtf",
		`{\rtf1\ansi\uc1 \u20320?\u22909?\par \'e9\'e8 \'c4\'e3}`,
		false, core.RGB(testRichInk), core.RGB(0x007aff),
	)
	if got := richSpansText(unicode); got != "你好\néè Äã" {
		t.Fatalf("rtf unicode text = %q", got)
	}
	gbk := richPreviewSpans(
		"rtf",
		`{\rtf1\ansi\ansicpg936 \'c4\'e3\'ba\'c3}`,
		false, core.RGB(testRichInk), core.RGB(0x007aff),
	)
	if got := richSpansText(gbk); got != "你好" {
		t.Fatalf("rtf gbk text = %q", got)
	}
}

func TestRichPreviewSpansSkipsRTFDestinationsAndTracksFlags(t *testing.T) {
	source := `{\rtf1{\fonttbl{\f0 X;}}{\*\generator Foo;}{\info{\title Secret}}` +
		`Visible \ul under\ulnone\strike  del\strike0\b\i  both\plain  plain}`
	spans := richPreviewSpans("rtf", source, false, core.RGB(testRichInk), core.RGB(0x007aff))
	if got := richSpansText(spans); got != "Visible under del both plain" {
		t.Fatalf("rtf text = %q", got)
	}
	if style, _ := richSpanStyleAt(spans, "under"); style.TextDecoration&core.TextDecorationUnderline == 0 {
		t.Fatalf("underline decoration = %v, want underline", style.TextDecoration)
	}
	if style, _ := richSpanStyleAt(spans, "del"); style.TextDecoration&core.TextDecorationLineThrough == 0 {
		t.Fatalf("strike decoration = %v, want line-through", style.TextDecoration)
	}
	style, _ := richSpanStyleAt(spans, "both")
	if style.FontWeight != core.FontWeightBold || style.FontStyle != core.FontStyleItalic {
		t.Fatalf("bold italic style = %+v", style)
	}
	if style, _ := richSpanStyleAt(spans, "plain"); style.FontWeight == core.FontWeightBold || style.FontStyle == core.FontStyleItalic {
		t.Fatalf("plain reset style = %+v", style)
	}
}

func TestRichPreviewSpansFallBackOnEmptyMarkup(t *testing.T) {
	ink, accent := core.RGB(testRichInk), core.RGB(0x007aff)
	for _, tc := range []struct {
		format string
		source string
	}{
		{"html", ""},
		{"html", "<style>p { color: red; }</style>"},
		{"rtf", ""},
		{"rtf", `{\rtf1{\fonttbl{\f0 X;}}}`},
		{"plain", "text"},
	} {
		if spans := richPreviewSpans(tc.format, tc.source, false, ink, accent); spans != nil {
			t.Fatalf("%s %q spans = %+v, want nil", tc.format, tc.source, spans)
		}
	}
}

func TestPanelPreviewRendersRichHTML(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Rich clip", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled:    true,
			Kind:       "text",
			Title:      "Rich clip",
			Text:       "Rich HTML",
			RichFormat: "html",
			RichText:   "<p>Rich <b>HTML</b></p>",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Rich clip", 2*time.Second)
	app.Press("text:Rich clip")
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	views := app.Query("text:Rich HTML")
	if len(views) != 1 {
		t.Fatalf("rich preview text views = %d, want 1", len(views))
	}
	view := views[0]
	at := strings.Index(view.Text, "HTML")
	matched := false
	for _, span := range view.Spans {
		if at >= span.Start && at < span.End {
			matched = true
			if span.Style.Font.Weight != core.FontWeightBold {
				t.Fatalf("HTML span weight = %v, want bold", span.Style.Font.Weight)
			}
		}
	}
	if !matched {
		t.Fatalf("no span covers HTML in %+v", view.Spans)
	}
}
