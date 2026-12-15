//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	previewFileIconSize      = 40.0
	previewFileRowHeight     = 44.0
	previewFileRowGap        = 10.0
	previewFileIconGap       = 12.0
	previewFileNameHeight    = 18.0
	previewFileDetailHeight  = 14.0
	previewFileNameDetailGap = 2.0
	previewFileNoteGap       = 8.0
	previewFileNoteHeight    = 16.0
)

type previewFileRow struct {
	view   objc.ID
	icon   objc.ID
	name   objc.ID
	detail objc.ID
}

// previewShowsFileList reports whether the preview body is the structured file
// list. A single readable image file still takes the image preview path.
func previewShowsFileList(content presentation.PreviewContent) bool {
	return content.Kind == "files" && content.ImagePath == "" &&
		content.FileList != nil && len(content.FileList.Files) > 0
}

func previewFileListHeight(count int, hasNote bool) float64 {
	if count <= 0 {
		return 0
	}
	height := float64(count)*previewFileRowHeight + float64(count-1)*previewFileRowGap
	if hasNote {
		height += previewFileNoteGap + previewFileNoteHeight
	}
	return height
}

func (p *Panel) buildFilePreview() {
	p.previewFileList = objc.ID(class("NSView")).Send(sel("new"))
	p.previewFileList.Send(sel("setAutoresizesSubviews:"), false)

	p.previewFileNote = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	p.previewFileNote.Send(sel("setFont:"), systemFont(previewMetaFontSize))
	p.previewFileNote.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	p.previewFileNote.Send(sel("setLineBreakMode:"), int64(4))
	p.previewFileNote.Send(sel("setMaximumNumberOfLines:"), int64(1))
	p.previewFileNote.Send(sel("setHidden:"), true)
	p.previewFileList.Send(sel("addSubview:"), p.previewFileNote)
}

func (p *Panel) setFilePreviewContent(files []presentation.HistoryFile, note string) {
	p.clearFilePreviewRows()
	for _, file := range files {
		p.appendFilePreviewRow(file)
	}
	if note == "" {
		p.previewFileNote.Send(sel("setStringValue:"), nsString(""))
		p.previewFileNote.Send(sel("setHidden:"), true)
		return
	}
	p.previewFileNote.Send(sel("setStringValue:"), nsString(note))
	p.previewFileNote.Send(sel("setHidden:"), false)
}

func (p *Panel) appendFilePreviewRow(file presentation.HistoryFile) {
	view := objc.ID(class("NSView")).Send(sel("new"))
	view.Send(sel("setAutoresizesSubviews:"), false)
	view.Send(sel("setAccessibilityElement:"), true)
	view.Send(sel("setAccessibilityRole:"), nsString("AXGroup"))
	view.Send(sel("setAccessibilityLabel:"), nsString(file.Name))
	if file.Path != "" {
		view.Send(sel("setAccessibilityHelp:"), nsString(file.Path))
		view.Send(sel("setToolTip:"), nsString(file.Path))
	}

	icon := objc.ID(class("NSImageView")).Send(sel("new"))
	icon.Send(sel("setImageScaling:"), int64(3))
	icon.Send(sel("setImageAlignment:"), int64(5))
	icon.Send(sel("setAccessibilityElement:"), false)
	image := objc.ID(0)
	if file.IconPath != "" {
		image = loadIconImage(file.IconPath)
	}
	if image != 0 {
		clearFileKindIcon(icon)
		icon.Send(sel("setImage:"), image)
		icon.Send(sel("setContentTintColor:"), objc.ID(0))
	} else {
		setFileKindIconSize(icon, file, previewFileIconSize)
	}
	view.Send(sel("addSubview:"), icon)
	icon.Send(sel("release"))

	name := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(file.Name))
	name.Send(sel("setFont:"), systemFont(previewTextFontSize))
	name.Send(sel("setTextColor:"), previewFileNameColor(file))
	name.Send(sel("setLineBreakMode:"), int64(5))
	name.Send(sel("setMaximumNumberOfLines:"), int64(1))
	name.Send(sel("setUsesSingleLineMode:"), true)
	name.Send(sel("setSelectable:"), false)
	if file.Path != "" {
		name.Send(sel("setToolTip:"), nsString(file.Path))
		name.Send(sel("setAccessibilityHelp:"), nsString(file.Path))
	}
	view.Send(sel("addSubview:"), name)

	detailText := file.Detail
	if detailText == "" && file.Missing {
		detailText = i18n.T(i18n.FileMissing)
	}
	detail := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(detailText))
	detail.Send(sel("setFont:"), systemFont(previewMetaFontSize))
	detail.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	detail.Send(sel("setLineBreakMode:"), int64(4))
	detail.Send(sel("setMaximumNumberOfLines:"), int64(1))
	detail.Send(sel("setSelectable:"), false)
	view.Send(sel("addSubview:"), detail)

	p.previewFileList.Send(sel("addSubview:"), view)
	view.Send(sel("release"))
	p.previewFileRows = append(p.previewFileRows, previewFileRow{view: view, icon: icon, name: name, detail: detail})
}

func previewFileNameColor(file presentation.HistoryFile) objc.ID {
	if file.Missing {
		return objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	}
	return objc.ID(classNSColor).Send(sel("labelColor"))
}

func (p *Panel) clearFilePreviewRows() {
	for _, row := range p.previewFileRows {
		clearFileKindIcon(row.icon)
		row.view.Send(sel("removeFromSuperview"))
	}
	p.previewFileRows = nil
	if p.previewFileNote != 0 {
		p.previewFileNote.Send(sel("setStringValue:"), nsString(""))
		p.previewFileNote.Send(sel("setHidden:"), true)
	}
}

func (p *Panel) clearFilePreviewContent() {
	p.clearFilePreviewRows()
	if p.previewScroll != 0 && p.previewText != 0 {
		p.previewScroll.Send(sel("setDocumentView:"), p.previewText)
	}
}

func (p *Panel) layoutFilePreview(content presentation.PreviewContent, width, contentHeight float64) {
	listHeight := previewFileListHeight(len(content.FileList.Files), content.FileList.Note != "")
	setFrame(p.previewFileList, 0, 0, width, listHeight)
	top := listHeight
	for index, row := range p.previewFileRows {
		top -= previewFileRowHeight
		setFrame(row.view, 0, top, width, previewFileRowHeight)
		setFrame(row.icon, previewPadding, (previewFileRowHeight-previewFileIconSize)/2,
			previewFileIconSize, previewFileIconSize)
		textX := previewPadding + previewFileIconSize + previewFileIconGap
		textWidth := width - textX - previewPadding
		blockTop := (previewFileRowHeight + previewFileNameHeight + previewFileNameDetailGap + previewFileDetailHeight) / 2
		setFrame(row.name, textX, blockTop-previewFileNameHeight, textWidth, previewFileNameHeight)
		setFrame(row.detail, textX,
			blockTop-previewFileNameHeight-previewFileNameDetailGap-previewFileDetailHeight,
			textWidth, previewFileDetailHeight)
		if index < len(p.previewFileRows)-1 {
			top -= previewFileRowGap
		}
	}
	if content.FileList.Note != "" {
		top -= previewFileNoteGap
		top -= previewFileNoteHeight
		setFrame(p.previewFileNote, previewPadding, top, width-2*previewPadding, previewFileNoteHeight)
	}
	clip := p.previewScroll.Send(sel("contentView"))
	clip.Send(sel("scrollToPoint:"), CGPoint{Y: max(0, listHeight-contentHeight)})
	p.previewScroll.Send(sel("reflectScrolledClipView:"), clip)
}
