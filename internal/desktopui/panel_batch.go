package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/nsgo-iconify/icons/tabler"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func selectionTools(cx *core.Scope, state *panelState) core.Node {
	if state.model.ReadOnly || state.model.History == nil {
		return core.Group{}
	}
	button := func(cx *core.Scope, id string, key i18n.Key, icon functionalIcon, action func()) core.Node {
		label := func() string { return i18n.T(key) }
		return panelIconButton(cx, iconButtonSpec{icon: icon, label: label, tooltip: label, testID: "history-" + id, size: 26, onPress: action})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if !state.selecting() {
			return button(cx, "multi", i18n.MultiSelect, tabler.Checklist, state.beginSelection)
		}
		tools := core.Group{button(cx, "all", i18n.SelectResults, tabler.SelectAll, state.selectResults)}
		if state.multi.Len() > 0 {
			opts := state.multi.Options()
			if opts.Text || opts.Files {
				copyLabel, pasteLabel := opts.TransferLabels()
				tools = append(tools, button(cx, "batch-paste", pasteLabel, iconClipboard, state.pasteItem), button(cx, "batch-copy", copyLabel, iconCopy, func() { state.copyItem(false) }))
			}
			tools = append(tools, ui.Menu{Face: panelMenuFace(cx, iconButtonSpec{icon: iconDots, size: 26}), Placement: core.PlaceTop, Align: core.AlignEnd, LabelFunc: func() string { return i18n.T(i18n.SelectionActions) }, TestID: "history-batch-menu", Children: batchMenu(cx, state)})
			if opts.Deletable > 0 {
				tools = append(tools, button(cx, "batch-delete", i18n.CommonDelete, iconTrash, state.requestDelete))
			}
		}
		return append(tools, button(cx, "exit-multi", i18n.ExitSelection, tabler.X, state.endSelection))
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
	}
	if state.multi.Len() > 1 {
		add(i18n.ReverseSelection, tabler.ArrowsSort, "reverse", func() { state.multi.Reverse(); state.selectionChanged() })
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
