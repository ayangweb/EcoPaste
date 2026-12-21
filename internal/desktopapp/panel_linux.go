//go:build linux

package desktopapp

import (
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func fillClipboardPanel(app *core.Scope, model desktopui.Model, handles *panelHandles) {
	view := desktopui.ClipboardPanel(model)
	handles.main = desktop.OpenPanel(app, desktop.PanelOptions{
		Width:       panelWidth,
		Height:      panelHeight,
		Transparent: true,
		NoAnimation: true,
	}, func(cx *core.Scope) core.Node {
		handles.mainScope = cx
		return view(cx)
	})
}

func preparePanelShow(handles *panelHandles) {
	if handles == nil {
		return
	}
	if handles.mainScope != nil && desktop.Capabilities(handles.mainScope).Level {
		desktop.SetWindowLevel(handles.mainScope, desktop.WindowLevelFloating)
	}
}
