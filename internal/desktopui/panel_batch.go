package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func selectionToggleButton(cx *core.Scope, state *panelState) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		selecting := state.selecting()
		icon := iconSquareCheck
		label, tooltip := i18n.MultiSelect, i18n.MultiSelectTooltip
		testID, action := "history-multi", state.beginSelection
		if selecting {
			icon = iconX
			label, tooltip = i18n.ExitSelection, i18n.ExitSelectionTooltip
			testID, action = "history-exit-multi", state.endSelection
		}
		return panelIconButton(cx, iconButtonSpec{
			icon:     icon,
			label:    func() string { return i18n.T(label) },
			tooltip:  func() string { return i18n.T(tooltip) },
			testID:   testID,
			size:     panelHeaderIconSize,
			selected: func() bool { return selecting },
			onPress:  action,
		})
	})
}

func batchMenu(cx *core.Scope, state *panelState) []core.Node {
	opts := state.multi.Options()
	var children []core.Node
	add := func(key i18n.Key, icon functionalIcon, id string, fn func()) {
		children = append(children, ui.MenuItem{TextFunc: func() string { return i18n.T(key) }, Icon: icon, TestID: "batch-" + id, OnSelect: fn})
	}
	if opts.Text || opts.Files {
		copyLabel, pasteLabel := opts.TransferLabels()
		add(pasteLabel, iconClipboard, "paste", state.pasteItem)
		add(copyLabel, iconCopy, "copy", func() { state.copyItem(false) })
		if state.multi.Len() > 1 {
			add(i18n.BatchPasteReverse, iconClipboard, "paste-reverse", func() { state.requestBatchOrder(presentation.BatchPaste, "", true) })
			add(i18n.BatchCopyReverse, iconCopy, "copy-reverse", func() { state.requestBatchOrder(presentation.BatchCopy, "", true) })
		}
	}
	if len(children) > 0 {
		children = append(children, ui.MenuSeparator{})
	}
	favorite, star := i18n.MenuFavorite, iconStar
	if opts.Favorite == presentation.BatchUnfavorite {
		favorite, star = i18n.MenuUnfavorite, iconStarFilled
	}
	add(favorite, star, "favorite", func() { state.toggle(true) })
	pin, pinIcon := i18n.MenuPin, iconPin
	if opts.Pin == presentation.BatchUnpin {
		pin, pinIcon = i18n.MenuUnpin, iconPinFilled
	}
	add(pin, pinIcon, "pin", func() { state.toggle(false) })
	children = append(children, moveToGroupMenu(cx, state, presentation.HistoryRow{GroupID: opts.GroupID}))
	if opts.Deletable > 0 {
		children = append(children, ui.MenuSeparator{}, ui.MenuItem{TextFunc: func() string { return i18n.T(i18n.CommonDelete) }, Icon: iconTrash, Variant: ui.MenuItemDanger, TestID: "batch-delete", OnSelect: state.requestDelete})
	}
	return children
}
