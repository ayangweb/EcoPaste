//go:build darwin

package macos

import (
	"math"
	"strings"
	"unicode/utf16"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	previewTitleTag = 200
	previewMetaTag  = 201

	// The popover content is fully transparent: it has no backdrop, card
	// fill or divider. A single vertical rhythm — a compact title/meta header,
	// a short gap, then the body — carries the hierarchy instead.
	previewPadding        = popoverContentPadding
	previewWidth          = 380.0
	previewMinWidth       = 240.0
	previewMaxWidth       = 420.0
	previewTitleHeight    = 18.0
	previewMetaHeight     = 15.0
	previewHeaderGap      = 3.0
	previewContentGap     = 10.0
	previewMinHeight      = 92.0
	previewImageMinHeight = 180.0
	previewMaxHeight      = 460.0
	previewScreenMargin   = 72.0
	previewTextInset      = 1.0
	previewTextFontSize   = 13.0
	previewMetaFontSize   = 11.0
	previewTitleFontSize  = 13.0
	previewLineSpacing    = 3.0
)

var (
	previewViewClass     objc.Class
	popoverDelegateClass objc.Class

	panelsByPreviewView = map[objc.ID]*Panel{}
	panelsByPopover     = map[objc.ID]*Panel{}
)

func registerPreviewTargets() {
	var err error
	previewViewClass, err = objc.RegisterClass("EcoPastePreviewView", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("acceptsFirstResponder"), Fn: func(_ objc.ID, _ objc.SEL) bool { return true }},
			{Cmd: sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				p := panelsByPreviewView[self]
				if p != nil && send[uint16](event, sel("keyCode")) == keyEscape {
					p.cx.Emit("hidePreview", nil)
					return
				}
				sendSuper[objc.ID](self, previewViewClass, sel("keyDown:"), event)
			}},
			{Cmd: sel("cancelOperation:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if p := panelsByPreviewView[self]; p != nil {
					p.cx.Emit("hidePreview", nil)
				}
			}},
		})
	if err != nil {
		panic(err)
	}
	popoverDelegateClass, err = objc.RegisterClass("EcoPastePopoverDelegate", class("NSObject"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("popoverWillClose:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if p := panelsByPopover[self]; p != nil {
					p.previewClosing = true
				}
			}},
			{Cmd: sel("popoverDidClose:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				p := panelsByPopover[self]
				if p == nil {
					return
				}
				p.previewClosing = false
				if p.previewPending.Active {
					content := p.previewPending
					p.previewPending = presentation.PreviewContent{}
					p.setPreview(content)
					return
				}
				// Hiding an offscreen anchor keeps the preview session open
				// so scrolling back can restore it on the selected row.
				if p.previewAnchorHide {
					return
				}
				p.clearPreviewContent()
				if !p.previewing {
					return
				}
				p.previewing = false
				p.cx.Emit("hidePreview", nil)
				window := p.view.Send(sel("window"))
				if window != 0 && !send[bool](window, sel("isKeyWindow")) &&
					!p.pinned && send[bool](window, sel("isVisible")) {
					p.cx.Emit("blurHide", nil)
				}
			}},
		})
	if err != nil {
		panic(err)
	}
}

func (p *Panel) buildPreview() {
	p.preview = objc.ID(previewViewClass).Send(sel("new"))
	p.preview.Send(sel("setAutoresizesSubviews:"), false)
	setFrame(p.preview, 0, 0, previewWidth, previewMinHeight)
	p.buildPreviewContent()
	p.buildPreviewPopover()
	panelsByPreviewView[p.preview] = p
	panelsByPopover[p.previewDelegate] = p
}

func (p *Panel) buildPreviewContent() {
	p.previewTitle = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	p.previewTitle.Send(sel("setTag:"), int64(previewTitleTag))
	p.previewTitle.Send(sel("setFont:"), objc.ID(classNSFont).Send(sel("boldSystemFontOfSize:"), previewTitleFontSize))
	p.previewTitle.Send(sel("setLineBreakMode:"), int64(4))
	p.previewTitle.Send(sel("setMaximumNumberOfLines:"), int64(1))

	p.previewMeta = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	p.previewMeta.Send(sel("setTag:"), int64(previewMetaTag))
	p.previewMeta.Send(sel("setFont:"), systemFont(previewMetaFontSize))
	p.previewMeta.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	p.previewMeta.Send(sel("setLineBreakMode:"), int64(4))
	p.previewMeta.Send(sel("setMaximumNumberOfLines:"), int64(1))

	p.previewText = objc.ID(class("NSTextView")).Send(sel("alloc")).Send(sel("initWithFrame:"),
		CGRect{})
	p.previewText.Send(sel("setEditable:"), false)
	p.previewText.Send(sel("setSelectable:"), true)
	p.previewText.Send(sel("setDrawsBackground:"), false)
	p.previewText.Send(sel("setFont:"), systemFont(previewTextFontSize))
	p.previewText.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("labelColor")))
	// Horizontal padding lives in the text view, not in the scroll view, so the
	// scroller stays pinned to the popover's right edge.
	p.previewText.Send(sel("setTextContainerInset:"), CGSize{Width: previewPadding, Height: previewTextInset})
	p.previewText.Send(sel("setVerticallyResizable:"), true)
	p.previewText.Send(sel("setHorizontallyResizable:"), false)
	p.previewText.Send(sel("setAutoresizingMask:"), int64(2))
	if container := p.previewText.Send(sel("textContainer")); container != 0 {
		container.Send(sel("setWidthTracksTextView:"), true)
		container.Send(sel("setContainerSize:"), CGSize{Width: 10000, Height: 10000})
		container.Send(sel("setLineFragmentPadding:"), 0.0)
	}

	// Full-width scroll view keeps its scroller on the right edge; the text
	// inset above provides the left/right content padding without shrinking it.
	p.previewScroll = newPopoverContentScrollView()
	p.previewScroll.Send(sel("setDocumentView:"), p.previewText)
	p.previewText.Send(sel("release"))

	p.previewImage = objc.ID(class("NSImageView")).Send(sel("new"))
	p.previewImage.Send(sel("setImageScaling:"), int64(3))
	p.previewImage.Send(sel("setImageAlignment:"), int64(5))
	p.previewImage.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.PreviewImageLabel)))

	// No backdrop or divider: the popover's own translucent chrome is the
	// only surface, so the content sits directly on the main panel material.
	p.preview.Send(sel("addSubview:"), p.previewTitle)
	p.preview.Send(sel("addSubview:"), p.previewMeta)
	p.preview.Send(sel("addSubview:"), p.previewScroll)
	p.preview.Send(sel("addSubview:"), p.previewImage)
	p.previewScroll.Send(sel("release"))
	p.previewImage.Send(sel("release"))
}

func (p *Panel) setPreview(content presentation.PreviewContent) {
	if !content.Active {
		p.previewPending = presentation.PreviewContent{}
		if p.previewing {
			closing := p.previewClosing || (p.previewPopover != 0 && send[bool](p.previewPopover, sel("isShown")))
			p.previewing = false
			p.closePreview()
			// A visible popover keeps its content through the closing animation;
			// an unshown preview has no close callback to release it later.
			if !closing {
				p.clearPreviewContent()
			}
			p.updateEmptyState()
			p.makeSearchFirstResponder()
		}
		return
	}

	p.previewing = true
	// Keep the closing view unchanged until AppKit finishes its animation;
	// only the latest request needs rendering after didClose.
	if p.previewClosing {
		p.previewPending = content
		p.updateEmptyState()
		return
	}
	p.previewTitle.Send(sel("setStringValue:"), nsString(content.Title))
	p.previewMeta.Send(sel("setStringValue:"), nsString(content.Meta))

	text := attributedPreview(content.RichText, content.RichFormat)
	image := objc.ID(0)
	if content.ImagePath != "" {
		image = loadImage(content.ImagePath)
	}
	width, height := previewSizeWithAttributedText(content, image, p.maxPreviewHeight(), text)
	setPopoverContentSize(p.previewPopover, p.preview, width, height)
	p.setTextPreview(content, text)
	p.setPreviewImage(image, width, height, content.Meta)
	layoutPreview(p, content, width, height)
	p.showPreviewAtSelection()

	p.updateEmptyState()
}

func (p *Panel) clearPreviewContent() {
	p.previewImage.Send(sel("setImage:"), objc.ID(0))
	p.previewImageSize = CGSize{}
	p.previewText.Send(sel("setString:"), nsString(""))
	p.previewTitle.Send(sel("setStringValue:"), nsString(""))
	p.previewMeta.Send(sel("setStringValue:"), nsString(""))
}

func (p *Panel) setPreviewImage(image objc.ID, width, height float64, meta string) {
	hasImage := image != 0
	p.previewScroll.Send(sel("setHidden:"), hasImage)
	p.previewImage.Send(sel("setHidden:"), !hasImage)
	if !hasImage {
		p.previewImage.Send(sel("setImage:"), objc.ID(0))
		p.previewImageSize = CGSize{}
		return
	}
	size := send[CGSize](image, sel("size"))
	if size.Width <= 0 || size.Height <= 0 {
		p.previewImage.Send(sel("setImage:"), objc.ID(0))
		p.previewImageSize = CGSize{}
		return
	}
	scale := math.Min(1, math.Min((width-2*previewPadding)/size.Width,
		previewContentHeight(height, meta)/size.Height))
	p.previewImageSize = CGSize{Width: size.Width * scale, Height: size.Height * scale}
	p.previewImage.Send(sel("setImage:"), image)
}

func (p *Panel) setTextPreview(content presentation.PreviewContent, attr objc.ID) {
	if attr != 0 {
		if storage := p.previewText.Send(sel("textStorage")); storage != 0 {
			storage.Send(sel("setAttributedString:"), attr)
			p.previewText.Send(sel("scrollRangeToVisible:"), NSRange{})
		}
		return
	}
	if content.Text == "" {
		p.previewText.Send(sel("setString:"), nsString(""))
		return
	}
	if content.Kind == "files" {
		p.setFilePreviewText(content.Text)
		return
	}
	// Build plain preview text with the same type scale and line spacing the
	// height measurement uses, so short text sits tight and long text reads
	// comfortably.
	paragraph := previewParagraphStyle()
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), systemFont(previewTextFontSize), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), objc.ID(classNSColor).Send(sel("labelColor")), nsString("NSColor"))
	attributes.Send(sel("setObject:forKey:"), paragraph, nsString("NSParagraphStyle"))
	paragraph.Send(sel("release"))
	plainText := objc.ID(class("NSAttributedString")).Send(sel("alloc")).
		Send(sel("initWithString:attributes:"), nsString(content.Text), attributes)
	if plainText != 0 {
		if storage := p.previewText.Send(sel("textStorage")); storage != 0 {
			storage.Send(sel("setAttributedString:"), plainText)
		}
		plainText.Send(sel("release"))
	}
	p.previewText.Send(sel("scrollRangeToVisible:"), NSRange{})
}

// setFilePreviewText renders a file list with a clear hierarchy: the file name
// line uses the primary label at body size, while each path line drops to the
// secondary color at a smaller size. It avoids cards, icons or bullets so the
// list stays as light as the rest of the preview.
func (p *Panel) setFilePreviewText(text string) {
	paragraph := previewParagraphStyle()
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), systemFont(previewTextFontSize), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), objc.ID(classNSColor).Send(sel("labelColor")), nsString("NSColor"))
	attributes.Send(sel("setObject:forKey:"), paragraph, nsString("NSParagraphStyle"))
	paragraph.Send(sel("release"))
	result := objc.ID(class("NSMutableAttributedString")).Send(sel("alloc")).
		Send(sel("initWithString:attributes:"), nsString(text), attributes)
	pathAttributes := attributes.Send(sel("mutableCopy"))
	pathAttributes.Send(sel("setObject:forKey:"), systemFont(previewMetaFontSize), nsString("NSFont"))
	pathAttributes.Send(sel("setObject:forKey:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), nsString("NSColor"))
	textLength := uint64(send[uint](result, sel("length")))
	var offset uint64
	for line := range strings.SplitSeq(text, "\n") {
		var length uint64
		for _, character := range line {
			length += uint64(utf16.RuneLen(character))
		}
		if isPreviewPathLine(line) {
			span := length
			// The per-line style also covers its newline. AppKit ranges count
			// UTF-16 units, including both halves of supplementary characters.
			if offset+span < textLength {
				span++
			}
			result.Send(sel("addAttributes:range:"), pathAttributes, NSRange{Location: offset, Length: span})
		}
		offset += length + 1
	}
	pathAttributes.Send(sel("release"))
	if storage := p.previewText.Send(sel("textStorage")); storage != 0 {
		storage.Send(sel("setAttributedString:"), result)
	}
	result.Send(sel("release"))
	p.previewText.Send(sel("scrollRangeToVisible:"), NSRange{})
}

// isPreviewPathLine reports whether a file-list line is a filesystem path
// rather than the name/detail headline.
func isPreviewPathLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "~")
}

// previewParagraphStyle is the shared line rhythm for plain preview text.
// Height measurement uses the same style so the popover never clips a line.
func previewParagraphStyle() objc.ID {
	style := objc.ID(class("NSMutableParagraphStyle")).Send(sel("new"))
	style.Send(sel("setLineSpacing:"), previewLineSpacing)
	style.Send(sel("setParagraphSpacing:"), 0.0)
	return style
}

// previewHeaderHeight is the title/meta block above the body. The meta line
// is only reserved when there is metadata to show.
func previewHeaderHeight(meta string) float64 {
	if meta == "" {
		return previewTitleHeight
	}
	return previewTitleHeight + previewHeaderGap + previewMetaHeight
}

// previewChrome is everything outside the body: outer padding, header and the
// gap between header and body.
func previewChrome(meta string) float64 {
	return 2*previewPadding + previewHeaderHeight(meta) + previewContentGap
}

// maxPreviewHeight keeps the popover inside the screen it is anchored to,
// leaving room for the anchor row and menu bar instead of running off-screen.
func (p *Panel) maxPreviewHeight() float64 {
	limit := previewMaxHeight
	if window := p.view.Send(sel("window")); window != 0 {
		if screen := send[objc.ID](window, sel("screen")); screen != 0 {
			frame := send[CGRect](screen, sel("visibleFrame"))
			if frame.Size.Height > 0 {
				available := frame.Size.Height - previewScreenMargin
				if available < limit {
					limit = available
				}
			}
		}
	}
	return min(max(limit, previewImageMinHeight), previewMaxHeight)
}

func previewSizeWithAttributedText(content presentation.PreviewContent, image objc.ID, maxHeight float64, text objc.ID) (float64, float64) {
	if maxHeight < previewMinHeight {
		maxHeight = previewMinHeight
	}
	chrome := previewChrome(content.Meta)
	if image != 0 {
		size := send[CGSize](image, sel("size"))
		if size.Width > 0 && size.Height > 0 {
			availWidth := previewMaxWidth - 2*previewPadding
			availHeight := math.Max(1, maxHeight-chrome)
			scale := math.Min(1, math.Min(availWidth/size.Width, availHeight/size.Height))
			width := min(max(size.Width*scale+2*previewPadding, previewMinWidth), previewMaxWidth)
			height := min(max(size.Height*scale+chrome, previewImageMinHeight), maxHeight)
			return width, height
		}
	}
	bodyHeight := previewTextHeight(content, text)
	return previewWidth, min(max(chrome+bodyHeight, previewMinHeight), maxHeight)
}

func previewTextHeight(content presentation.PreviewContent, text objc.ID) float64 {
	width := previewWidth - 2*previewPadding
	if text != 0 {
		rect := send[CGRect](text, sel("boundingRectWithSize:options:"),
			CGSize{Width: width, Height: 10000}, uint64(3))
		return rect.Size.Height + 2*previewTextInset
	}
	if content.Text == "" {
		return 40
	}
	paragraph := previewParagraphStyle()
	defer paragraph.Send(sel("release"))
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), systemFont(previewTextFontSize), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"),
		objc.ID(classNSColor).Send(sel("labelColor")), nsString("NSColor"))
	attributes.Send(sel("setObject:forKey:"), paragraph, nsString("NSParagraphStyle"))
	rect := send[CGRect](nsString(content.Text), sel("boundingRectWithSize:options:attributes:"),
		CGSize{Width: width, Height: 10000}, uint64(3), attributes)
	return rect.Size.Height + 2*previewTextInset
}

func (p *Panel) makeSearchFirstResponder() {
	window := p.view.Send(sel("window"))
	if window != 0 {
		window.Send(sel("makeFirstResponder:"), p.search)
	}
}

func layoutPreview(p *Panel, content presentation.PreviewContent, width, height float64) {
	headerHeight := previewHeaderHeight(content.Meta)
	titleY := height - previewPadding - previewTitleHeight
	setFrame(p.previewTitle, previewPadding, titleY, width-2*previewPadding, previewTitleHeight)
	if content.Meta != "" {
		metaY := titleY - previewHeaderGap - previewMetaHeight
		setFrame(p.previewMeta, previewPadding, metaY, width-2*previewPadding, previewMetaHeight)
		p.previewMeta.Send(sel("setHidden:"), false)
	} else {
		p.previewMeta.Send(sel("setHidden:"), true)
	}

	contentY := previewPadding
	contentHeight := height - 2*previewPadding - headerHeight - previewContentGap
	if contentHeight < 0 {
		contentHeight = 0
	}
	layoutPopoverContentScroll(p.previewScroll, contentY, width, contentHeight)
	setFrame(p.previewImage,
		(width-p.previewImageSize.Width)/2,
		contentY+(contentHeight-p.previewImageSize.Height)/2,
		p.previewImageSize.Width, p.previewImageSize.Height)
}

func previewContentHeight(height float64, meta string) float64 {
	content := height - previewChrome(meta)
	if content < 0 {
		return 0
	}
	return content
}
