//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
)

type fileKindIcon struct {
	symbol *kubai.Symbol
	view   *nsgo.View
	size   float64
}

var fileKindIcons = map[objc.ID]fileKindIcon{}

func setFileKindIcon(icon objc.ID, entry presentation.HistoryFile) {
	setFileKindIconSize(icon, entry, fileRowIconSize)
}

func setFileKindIconSize(icon objc.ID, entry presentation.HistoryFile, size float64) {
	icon.Send(sel("setImage:"), objc.ID(0))
	icon.Send(sel("setContentTintColor:"), objc.ID(0))
	symbol := fileKindSymbol(entry)
	if existing, ok := fileKindIcons[icon]; ok && existing.symbol == symbol && existing.size == size {
		return
	}
	clearFileKindIcon(icon)
	view := newFileKindIconView(symbol, size)
	handle := objc.ID(view.Handle())
	handle.Send(sel("setAccessibilityElement:"), false)
	setFrame(handle, 0, 0, size, size)
	icon.Send(sel("addSubview:"), handle)
	fileKindIcons[icon] = fileKindIcon{symbol: symbol, view: view, size: size}
}

func newFileKindIconView(symbol *kubai.Symbol, size float64) *nsgo.View {
	view := nsgo.NewView(func(*core.Scope) core.Node {
		return kubai.Icon{
			Symbol: symbol, Size: core.Points(size),
			Hovered: func() bool { return false },
		}
	})
	return view
}

func clearFileKindIcon(icon objc.ID) {
	if existing, ok := fileKindIcons[icon]; ok {
		delete(fileKindIcons, icon)
		objc.ID(existing.view.Handle()).Send(sel("removeFromSuperview"))
		existing.view.Close()
	}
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
