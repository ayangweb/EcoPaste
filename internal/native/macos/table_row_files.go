//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func fillFileRows(cell objc.ID, files []presentation.HistoryFile) {
	for index := range maxRowFiles {
		icon := viewWithTag(cell, fileRowIconTag(index))
		label := viewWithTag(cell, fileRowLabelTag(index))
		if index >= len(files) {
			clearFileKindIcon(icon)
			icon.Send(sel("setHidden:"), true)
			icon.Send(sel("setImage:"), objc.ID(0))
			label.Send(sel("setHidden:"), true)
			continue
		}
		entry := files[index]
		var image objc.ID
		if entry.IconPath != "" {
			image = loadIconImage(entry.IconPath)
		}
		if image != 0 {
			clearFileKindIcon(icon)
			icon.Send(sel("setImage:"), image)
			icon.Send(sel("setContentTintColor:"), objc.ID(0))
		} else {
			setFileKindIcon(icon, entry)
		}
		icon.Send(sel("setHidden:"), false)
		label.Send(sel("setHidden:"), false)
	}
}

func setFileRowLabelText(label objc.ID, entry presentation.HistoryFile, tokens []string, selected bool) {
	color := historyRowFileLabelColor(selected, entry.Missing)
	font := label.Send(sel("font"))
	label.Send(sel("setTextColor:"), color)
	label.Send(sel("setAccessibilityHelp:"), objc.ID(0))
	if entry.Missing {
		label.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.FileMissing)))
	}
	attr := highlightedRowString(entry.Name, tokens, font, color, label)
	if attr == 0 && !entry.Missing {
		label.Send(sel("setStringValue:"), nsString(entry.Name))
		return
	}
	if attr == 0 {
		attr = objc.ID(class("NSMutableAttributedString")).Send(sel("alloc")).
			Send(sel("initWithString:"), nsString(entry.Name)).Send(sel("autorelease"))
		full := NSRange{Length: uint64(send[uint](attr, sel("length")))}
		attr.Send(sel("addAttribute:value:range:"), nsString("NSFont"), font, full)
		attr.Send(sel("addAttribute:value:range:"), nsString("NSColor"), color, full)
	}
	full := NSRange{Length: uint64(send[uint](attr, sel("length")))}
	// Attributed text uses its paragraph's truncation instead of the cell's setting.
	paragraph := objc.ID(class("NSMutableParagraphStyle")).Send(sel("new"))
	paragraph.Send(sel("setLineBreakMode:"), int64(4))
	attr.Send(sel("addAttribute:value:range:"), nsString("NSParagraphStyle"), paragraph, full)
	paragraph.Send(sel("release"))
	if entry.Missing {
		// AppKit aligns the single stroke with the font and truncates it with the name.
		style := objc.ID(class("NSNumber")).Send(sel("numberWithInteger:"), int64(1))
		attr.Send(sel("addAttribute:value:range:"), nsString("NSStrikethrough"), style, full)
	}
	label.Send(sel("setAttributedStringValue:"), attr)
}

func historyRowFileLabelColor(selected, missing bool) objc.ID {
	if selected {
		return objc.ID(classNSColor).Send(sel("alternateSelectedControlTextColor"))
	}
	if missing {
		return objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	}
	return objc.ID(classNSColor).Send(sel("labelColor"))
}
