//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// previewSize is the test entry point for the size calculation that
// production reaches through previewSizeWithAttributedText.
func previewSize(content presentation.PreviewContent, image objc.ID, maxHeight float64) (float64, float64) {
	text := attributedPreview(content.RichText, content.RichFormat)
	return previewSizeWithAttributedText(content, image, maxHeight, text)
}

func TestAttributedPreview(t *testing.T) {
	html := attributedPreview("<p>Hello <b>world</b></p>", "html")
	if html == 0 {
		t.Fatal("HTML preview did not produce an attributed string")
	}
	if text := strings.TrimSpace(goString(html.Send(sel("string")))); text != "Hello world" {
		t.Fatalf("HTML preview text = %q", text)
	}

	rtf := attributedPreview(`{\rtf1\ansi Hello \b world\b0}`, "rtf")
	if rtf == 0 {
		t.Fatal("RTF preview did not produce an attributed string")
	}
	if text := strings.TrimSpace(goString(rtf.Send(sel("string")))); text != "Hello world" {
		t.Fatalf("RTF preview text = %q", text)
	}
}

func TestSetPreviewRendersSharedRichText(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()

		cases := []struct {
			content presentation.PreviewContent
			want    string
		}{
			{
				content: presentation.PreviewContent{
					Active: true, Kind: "text", Title: "HTML", Text: "fallback",
					RichText: "<p>Rich <b>HTML</b></p>", RichFormat: "html",
				},
				want: "Rich HTML",
			},
			{
				content: presentation.PreviewContent{
					Active: true, Kind: "text", Title: "RTF", Text: "fallback",
					RichText: `{\rtf1\ansi Rich \b RTF\b0}`, RichFormat: "rtf",
				},
				want: "Rich RTF",
			},
		}
		for _, test := range cases {
			panel.setPreview(test.content)
			storage := panel.previewText.Send(sel("textStorage"))
			if got := strings.TrimSpace(goString(storage.Send(sel("string")))); got != test.want {
				t.Errorf("preview text = %q, want %q", got, test.want)
			}
		}
	})
}

func TestNormalizePreviewHTMLFlattensListParagraphs(t *testing.T) {
	input := `<ol start="1"><li><p>first</p></li><li><p>second</p></li></ol>`
	want := `<ol start="1"><li>first</li><li>second</li></ol>`
	if got := normalizePreviewHTML(input); got != want {
		t.Fatalf("normalized HTML = %q, want %q", got, want)
	}
}

func TestAttributedPreviewDropsImportedListMarkers(t *testing.T) {
	attr := attributedPreview(`<ol><li><p>first</p></li><li><p>second</p></li></ol>`, "html")
	if attr == 0 {
		t.Fatal("HTML list preview did not produce an attributed string")
	}
	style := objc.Send[objc.ID](attr, sel("attribute:atIndex:effectiveRange:"),
		nsString("NSParagraphStyle"), 0, objc.ID(0))
	if style == 0 {
		t.Fatal("list preview has no paragraph style")
	}
	lists := style.Send(sel("textLists"))
	if lists != 0 && objc.Send[uint](lists, sel("count")) != 0 {
		t.Fatalf("list markers remain: %d", objc.Send[uint](lists, sel("count")))
	}
}

func TestStyledPreviewHTMLUsesSystemTypography(t *testing.T) {
	text := `<html><head><title>Preview</title></head><body><p>Hello <b>world</b></p></body></html>`
	got := styledPreviewHTML(text)
	if !strings.Contains(got, `font-family: -apple-system`) {
		t.Fatalf("preview style missing from %q", got)
	}
	if strings.Index(got, "font-family") > strings.Index(got, "</head>") {
		t.Fatalf("preview style must be inserted inside the document head: %q", got)
	}
	if !strings.Contains(got, "<p>Hello <b>world</b></p>") {
		t.Fatalf("preview markup changed: %q", got)
	}
}

func TestStyledPreviewHTMLFindsMixedCaseHeadClose(t *testing.T) {
	text := `<HTML><HEAD><title>Preview</title></HEAD><BODY>body</BODY></HTML>`
	got := styledPreviewHTML(text)
	if !strings.Contains(got, previewHTMLStyle+`</HEAD>`) {
		t.Fatalf("preview style was not inserted before case-insensitive head close: %q", got)
	}
}

func TestAttributedPreviewKeepsNativeDefaultFont(t *testing.T) {
	attr := attributedPreview("<p>Hello <b>world</b></p>", "html")
	if attr == 0 {
		t.Fatal("HTML preview did not produce an attributed string")
	}
	font := objc.Send[objc.ID](attr, sel("attribute:atIndex:effectiveRange:"),
		nsString("NSFont"), 0, objc.ID(0))
	if font == 0 {
		t.Fatal("HTML preview has no font attribute")
	}
	if family := goString(font.Send(sel("familyName"))); strings.Contains(family, "Times") {
		t.Fatalf("default HTML preview fell back to %q", family)
	}
}

func TestAttributedPreviewPreservesExplicitFont(t *testing.T) {
	attr := attributedPreview(`<p style="font-family: Georgia">Georgia</p>`, "html")
	if attr == 0 {
		t.Fatal("HTML preview did not produce an attributed string")
	}
	font := objc.Send[objc.ID](attr, sel("attribute:atIndex:effectiveRange:"),
		nsString("NSFont"), 0, objc.ID(0))
	if font == 0 {
		t.Fatal("HTML preview has no font attribute")
	}
	if family := goString(font.Send(sel("familyName"))); family != "Georgia" {
		t.Fatalf("explicit HTML font family = %q, want Georgia", family)
	}
}

func TestAttributedPreviewPreservesExplicitColor(t *testing.T) {
	attr := attributedPreview(`<p>plain <span style="color: red">red</span></p>`, "html")
	if attr == 0 {
		t.Fatal("HTML preview did not produce an attributed string")
	}
	color := objc.Send[objc.ID](attr, sel("attribute:atIndex:effectiveRange:"),
		nsString("NSColor"), 6, objc.ID(0))
	if color == 0 {
		t.Fatal("colored preview text has no color attribute")
	}
	description := goString(color.Send(sel("description")))
	if !strings.Contains(description, "1 0 0 1") {
		t.Fatalf("explicit red was lost: %s", description)
	}
}

func TestAttributedPreviewColorsUnstyledText(t *testing.T) {
	attr := attributedPreview(`<p>plain</p>`, "html")
	if attr == 0 {
		t.Fatal("HTML preview did not produce an attributed string")
	}
	color := objc.Send[objc.ID](attr, sel("attribute:atIndex:effectiveRange:"),
		nsString("NSColor"), 0, objc.ID(0))
	if color == 0 {
		t.Fatal("unstyled preview text has no semantic color attribute")
	}
}

func TestPreviewInkNeedsLabelForDefaultContrast(t *testing.T) {
	if !previewInkNeedsLabel(0.1, 0.1, 0.1, true) {
		t.Fatal("dark ink should use the label color in dark appearance")
	}
	if !previewInkNeedsLabel(0.98, 0.98, 0.98, false) {
		t.Fatal("light ink should use the label color in light appearance")
	}
	if previewInkNeedsLabel(0.98, 0.1, 0.1, true) {
		t.Fatal("colored ink should keep its explicit color")
	}
	if previewInkNeedsLabel(0.1, 0.1, 0.1, false) {
		t.Fatal("dark ink has sufficient contrast in light appearance")
	}
}

func TestPreviewSizeFollowsTextHeight(t *testing.T) {
	width, height := previewSize(presentation.PreviewContent{Text: "hello"}, 0, previewMaxHeight)
	if width != previewWidth {
		t.Fatalf("preview width = %v, want %v", width, previewWidth)
	}
	if height < previewMinHeight || height > previewMaxHeight {
		t.Fatalf("preview height = %v, want %v...%v", height, previewMinHeight, previewMaxHeight)
	}
	if height >= 188 {
		t.Fatalf("short preview height = %v, want less than the previous minimum", height)
	}
}

func TestPreviewSizeKeepsSmallImagesReadable(t *testing.T) {
	image := objc.ID(class("NSImage")).Send(sel("new"))
	defer image.Send(sel("release"))
	image.Send(sel("setSize:"), CGSize{Width: 128, Height: 128})

	_, height := previewSize(presentation.PreviewContent{ImagePath: "ignored.png"}, image, previewMaxHeight)
	if height < previewImageMinHeight || height > previewMaxHeight {
		t.Fatalf("small image preview height = %v, want %v...%v", height, previewImageMinHeight, previewMaxHeight)
	}
}

func TestPreviewSizeClampsLongText(t *testing.T) {
	_, height := previewSize(presentation.PreviewContent{Text: strings.Repeat("line\n", 200)}, 0, previewMaxHeight)
	if height != previewMaxHeight {
		t.Fatalf("preview height = %v, want the %v cap", height, previewMaxHeight)
	}
}

// TestPreviewSizeReservesMetaHeader verifies the extra header line is counted
// so a metadata subtitle never overlaps the body.
func TestPreviewSizeReservesMetaHeader(t *testing.T) {
	body := "line one\nline two\nline three\nline four\nline five"
	_, withoutMeta := previewSize(presentation.PreviewContent{Text: body}, 0, previewMaxHeight)
	_, withMeta := previewSize(presentation.PreviewContent{Text: body, Meta: "文本 · 1 B"}, 0, previewMaxHeight)
	gap := withMeta - withoutMeta
	want := previewHeaderGap + previewMetaHeight
	if gap != want {
		t.Fatalf("meta header adds %v, want %v", gap, want)
	}
}

func TestIsPreviewPathLine(t *testing.T) {
	cases := map[string]bool{
		"/Users/demo/file.pdf":      true,
		"  /tmp/photo.heic":         true,
		"~/Documents/notes.txt":     true,
		"report.pdf · PDF · 2.4 MB": false,
		"":                          false,
		"relative/path.txt":         false,
	}
	for line, want := range cases {
		if got := isPreviewPathLine(line); got != want {
			t.Errorf("isPreviewPathLine(%q) = %v, want %v", line, got, want)
		}
	}
}

// TestPreviewScrollKeepsScrollerAtEdge locks in the scroll layout rule: the
// scroll view spans the full popover width so its scroller hugs the right edge,
// while horizontal padding lives in the text view's inset instead of shrinking
// the scroll view (which would pull the scroller inward).
func TestPreviewScrollKeepsScrollerAtEdge(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		defer panel.Close()

		inset := objc.Send[CGSize](panel.previewText, sel("textContainerInset"))
		if inset.Width != previewPadding {
			t.Fatalf("text container inset width = %v, want %v", inset.Width, previewPadding)
		}

		content := presentation.PreviewContent{Text: strings.Repeat("line\n", 100), Meta: "meta"}
		width, height := previewSize(content, 0, previewMaxHeight)
		layoutPreview(panel, content, width, height)
		frame := objc.Send[CGRect](panel.previewScroll, sel("frame"))
		if frame.Origin.X != 0 || frame.Size.Width != width {
			t.Fatalf("scroll frame = (%.1f,%.1f,%.1f), want x=0 width=%.1f",
				frame.Origin.X, frame.Origin.Y, frame.Size.Width, width)
		}
	})
}
