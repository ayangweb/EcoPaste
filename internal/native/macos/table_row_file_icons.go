//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
)

// kubaiIconSlot is a Kubai icon embedded in a row view slot. Hover motion is
// off so the icon holds no animation engine while the table reuses cells.
type kubaiIconSlot struct {
	symbol *kubai.Symbol
	view   *nsgo.View
	size   float64
}

// setKubaiIconSlot shows symbol in the slot view, reusing the embedded icon
// when it already draws the same symbol at the same size.
func setKubaiIconSlot(slots map[objc.ID]kubaiIconSlot, icon objc.ID, symbol *kubai.Symbol, size float64) {
	if existing, ok := slots[icon]; ok && existing.symbol == symbol && existing.size == size {
		return
	}
	clearKubaiIconSlot(slots, icon)
	view := nsgo.NewView(func(*core.Scope) core.Node {
		return kubai.Icon{
			Symbol: symbol, Size: core.Points(size),
			Hovered: func() bool { return false },
		}
	})
	handle := objc.ID(view.Handle())
	handle.Send(sel("setAccessibilityElement:"), false)
	setFrame(handle, 0, 0, size, size)
	icon.Send(sel("addSubview:"), handle)
	slots[icon] = kubaiIconSlot{symbol: symbol, view: view, size: size}
}

func clearKubaiIconSlot(slots map[objc.ID]kubaiIconSlot, icon objc.ID) {
	if existing, ok := slots[icon]; ok {
		delete(slots, icon)
		objc.ID(existing.view.Handle()).Send(sel("removeFromSuperview"))
		existing.view.Close()
	}
}

var fileKindIcons = map[objc.ID]kubaiIconSlot{}

func setFileKindIcon(icon objc.ID, entry presentation.HistoryFile) {
	setFileKindIconSize(icon, entry, fileRowIconSize)
}

func setFileKindIconSize(icon objc.ID, entry presentation.HistoryFile, size float64) {
	icon.Send(sel("setImage:"), objc.ID(0))
	icon.Send(sel("setContentTintColor:"), objc.ID(0))
	setKubaiIconSlot(fileKindIcons, icon, fileKindSymbol(entry), size)
}

func clearFileKindIcon(icon objc.ID) {
	clearKubaiIconSlot(fileKindIcons, icon)
}

func fileKindSymbol(entry presentation.HistoryFile) *kubai.Symbol {
	switch {
	case entry.IsDir:
		return kubai.Folder()
	case entry.IsImage:
		return kubai.Image()
	default:
		return kubai.File()
	}
}
