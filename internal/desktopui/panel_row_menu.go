package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func historyRowMenu(cx *core.Scope, state *panelState, item presentation.HistoryRow) []core.Node {
	favoriteIcon := iconStar
	if item.Favorite {
		favoriteIcon = iconStarFilled
	}
	pinIcon := iconPin
	if item.Pinned {
		pinIcon = iconPinFilled
	}
	children := make([]core.Node, 0, 12)
	children = append(children,
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuPaste) },
			Icon:     iconClipboard,
			Shortcut: "enter",
			TestID:   "row-menu-paste",
			OnSelect: func() { state.pasteItem() },
		},
		ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuCopy) },
			Icon:     iconCopy,
			Shortcut: "mod+c",
			TestID:   "row-menu-copy",
			OnSelect: func() { state.copyItem(false) },
		},
	)
	if item.Kind == "text" {
		children = append(children, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuCopyPlain) },
			Icon:     iconFileText,
			Shortcut: "mod+alt+c",
			TestID:   "row-menu-copy-plain",
			OnSelect: func() { state.copyItem(true) },
		})
	}
	switch item.SubKind {
	case "url":
		children = append(children, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuOpenLink) },
			Icon:     iconExternalLink,
			Shortcut: "mod+o",
			TestID:   "row-menu-open",
			OnSelect: func() { state.openItem(item.ID) },
		})
	case "email":
		children = append(children, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuSendEmail) },
			Icon:     iconMail,
			Shortcut: "mod+o",
			TestID:   "row-menu-open",
			OnSelect: func() { state.openItem(item.ID) },
		})
	}
	if item.SubKind == "path" || item.Kind == "files" {
		children = append(children, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuRevealWindows) },
			Icon:     iconFolderOpen,
			Shortcut: "mod+o",
			TestID:   "row-menu-reveal",
			OnSelect: func() { state.revealItem(item.ID) },
		})
	}
	if item.Kind == "image" {
		children = append(children, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuSaveImage) },
			Icon:     iconPhotoDown,
			TestID:   "row-menu-save-image",
			OnSelect: func() { state.saveImage(item.ID) },
		})
	}
	children = append(children, ui.MenuItem{
		TextFunc: func() string {
			if strings.TrimSpace(item.Note) != "" {
				return i18n.T(i18n.MenuEditNote)
			}
			return i18n.T(i18n.MenuAddNote)
		},
		Icon:     iconNote,
		Shortcut: "mod+m",
		TestID:   "row-menu-note",
		OnSelect: func() { state.openNoteEditorFor(item.ID) },
	})
	shortcutTitle := i18n.MenuSetShortcut
	if item.Shortcut != "" {
		shortcutTitle = i18n.MenuChangeShortcut
	}
	children = append(children, ui.MenuItem{
		TextFunc: func() string { return i18n.T(shortcutTitle) },
		Icon:     iconKeyboard,
		TestID:   "row-menu-shortcut",
		OnSelect: func() { state.openItemShortcutEditorFor(item.ID) },
	})
	if item.Shortcut != "" {
		children = append(children, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.MenuClearShortcut) },
			Icon:     iconX,
			TestID:   "row-menu-clear-shortcut",
			OnSelect: func() { state.clearItemShortcutFor(item.ID) },
		})
	}
	children = append(children,
		ui.MenuSeparator{},
		ui.MenuItem{
			TextFunc: func() string {
				if item.Favorite {
					return i18n.T(i18n.MenuUnfavorite)
				}
				return i18n.T(i18n.MenuFavorite)
			},
			Icon:     favoriteIcon,
			Shortcut: "mod+d",
			TestID:   "row-menu-favorite",
			OnSelect: func() { state.toggle(true) },
		},
		ui.MenuItem{
			TextFunc: func() string {
				if item.Pinned {
					return i18n.T(i18n.MenuUnpin)
				}
				return i18n.T(i18n.MenuPin)
			},
			Icon:     pinIcon,
			Shortcut: "mod+t",
			TestID:   "row-menu-pin",
			OnSelect: func() { state.toggle(false) },
		},
		moveToGroupMenu(cx, state, item),
	)
	if item.CanDelete {
		children = append(children,
			ui.MenuSeparator{},
			ui.MenuItem{
				TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
				Icon:     iconTrash,
				Shortcut: "delete",
				Variant:  ui.MenuItemDanger,
				TestID:   "row-menu-delete",
				OnSelect: func() { state.requestDeleteFor(item.ID) },
			},
		)
	}
	return children
}

func moveToGroupMenu(cx *core.Scope, state *panelState, item presentation.HistoryRow) core.Node {
	groups := state.groups.Get()
	children := make([]core.Node, 0, len(groups)+2)
	children = append(children, ui.MenuItem{
		TextFunc: func() string { return i18n.T(i18n.MenuUngrouped) },
		Checked:  func() bool { return item.GroupID == "" },
		TestID:   "row-move-group-none",
		OnSelect: func() { state.moveToGroup(item.ID, "") },
	})
	if len(groups) > 0 {
		children = append(children, ui.MenuSeparator{})
		for _, group := range groups {
			group := group
			children = append(children, ui.MenuItem{
				Text:     group.Name,
				Checked:  func() bool { return item.GroupID == group.ID },
				TestID:   "row-move-group-" + group.ID,
				OnSelect: func() { state.moveToGroup(item.ID, group.ID) },
			})
		}
	}
	return ui.Submenu{
		TextFunc: func() string { return i18n.T(i18n.MenuMoveToGroup) },
		Key:      "row-move-group",
		Icon:     iconFolder,
		Children: children,
		TestID:   "row-menu-move-group",
	}
}
