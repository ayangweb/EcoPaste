//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
)

// rowKindIcons keeps the Kubai fallback in a row's source-icon slot while
// the row has no source application icon.
var rowKindIcons = map[objc.ID]kubaiIconSlot{}

// applySourceIcon puts the source application icon in the fixed left column.
// Rows without a usable icon fall back to the content kind's Kubai icon.
func applySourceIcon(cell objc.ID, row presentation.HistoryRow) {
	icon := viewWithTag(cell, rowIconTag)
	if row.SourceIconPath != "" {
		if image := loadIconImage(row.SourceIconPath); image != 0 {
			clearKubaiIconSlot(rowKindIcons, icon)
			icon.Send(sel("setImage:"), image)
			icon.Send(sel("setContentTintColor:"), objc.ID(0))
			return
		}
	}
	icon.Send(sel("setImage:"), objc.ID(0))
	icon.Send(sel("setContentTintColor:"), objc.ID(0))
	setKubaiIconSlot(rowKindIcons, icon, rowKindSymbol(row.Kind), historyRowIconSize)
}

// rowKindSymbol is the Kubai display icon for a history row kind.
func rowKindSymbol(kind string) *kubai.Symbol {
	switch kind {
	case "image":
		return kubai.Image()
	case "files":
		return kubai.Folder()
	default:
		return kubai.FileText()
	}
}
