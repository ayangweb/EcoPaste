package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func historyRowNode(cx *core.Scope, state *panelState, item presentation.HistoryRow) core.Node {
	row := historyRow(cx, item)
	if state.model.History == nil || state.model.ReadOnly {
		return row
	}
	return ui.ContextMenu{
		Trigger: row,
		TestID:  "history-row-" + item.ID,
		Style:   core.Style{Width: core.Pct(100)},
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				state.selectRow(item.ID)
			}
		},
		Children: historyRowMenu(cx, state, item),
	}
}

func historyRowMenu(cx *core.Scope, state *panelState, item presentation.HistoryRow) []core.Node {
	colors := ui.ColorsOf(cx)
	favoriteLabel := i18n.T(i18n.MenuFavorite)
	if item.Favorite {
		favoriteLabel = i18n.T(i18n.MenuUnfavorite)
	}
	pinLabel := i18n.T(i18n.MenuPin)
	if item.Pinned {
		pinLabel = i18n.T(i18n.MenuUnpin)
	}
	children := []core.Node{
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuPaste) },
			Leading:  kubai.Icon{Symbol: kubai.Clipboard(), Size: 14, Color: colors.Muted()},
			TestID:   "row-menu-paste",
			OnSelect: func() { state.pasteItem() },
		},
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuCopy) },
			Leading:  kubai.Icon{Symbol: kubai.Copy(), Size: 14, Color: colors.Muted()},
			Shortcut: "mod+c",
			TestID:   "row-menu-copy",
			OnSelect: func() { state.copyItem(false) },
		},
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuCopyPlain) },
			Leading:  kubai.Icon{Symbol: kubai.Copy(), Size: 14, Color: colors.Muted()},
			TestID:   "row-menu-copy-plain",
			OnSelect: func() { state.copyItem(true) },
		},
		ui.MenuSeparator{},
		ui.MenuItem{
			Text:     favoriteLabel,
			Leading:  kubai.Icon{Symbol: kubai.Star(), Size: 14, Color: colors.Muted()},
			Shortcut: "mod+d",
			TestID:   "row-menu-favorite",
			OnSelect: func() { state.toggle(true) },
		},
		ui.MenuItem{
			Text:     pinLabel,
			Leading:  kubai.Icon{Symbol: kubai.Pin(), Size: 14, Color: colors.Muted()},
			Shortcut: "mod+t",
			TestID:   "row-menu-pin",
			OnSelect: func() { state.toggle(false) },
		},
		moveToGroupMenu(cx, state, item),
		ui.MenuSeparator{},
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
			Leading:  kubai.Icon{Symbol: kubai.Trash(), Size: 14, Color: colors.Danger()},
			Shortcut: "delete",
			Variant:  ui.MenuItemDanger,
			Disabled: func() bool { return !item.CanDelete },
			TestID:   "row-menu-delete",
			OnSelect: func() { state.requestDeleteFor(item.ID) },
		},
	}
	return children
}

func moveToGroupMenu(cx *core.Scope, state *panelState, item presentation.HistoryRow) core.Node {
	children := []core.Node{
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuUngrouped) },
			Checked:  func() bool { return item.GroupID == "" },
			TestID:   "row-move-group-none",
			OnSelect: func() { state.moveToGroup(item.ID, "") },
		},
	}
	for _, group := range state.groups.Get() {
		group := group
		children = append(children, ui.MenuItem{
			Text:     group.Name,
			Checked:  func() bool { return item.GroupID == group.ID },
			TestID:   "row-move-group-" + group.ID,
			OnSelect: func() { state.moveToGroup(item.ID, group.ID) },
		})
	}
	return ui.Submenu{
		TextFunc: func() string { return i18n.T(i18n.MenuMoveToGroup) },
		Key:      "row-move-group",
		Children: children,
		TestID:   "row-menu-move-group",
	}
}
