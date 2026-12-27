package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// panelAlertCancel keeps Cancel out of the primary accent fill so the dialog
// keeps a single emphasized action, as macOS alerts do.
func panelAlertCancel(testID string, onPress func()) ui.AlertAction {
	return ui.AlertAction{
		TextFunc: func() string { return i18n.T(i18n.CommonCancel) },
		Variant:  ui.ButtonSecondary,
		Role:     core.AlertCancel,
		TestID:   testID,
		OnPress:  onPress,
	}
}

func panelDialogs(cx *core.Scope, state *panelState, colors ui.Colors, dark bool) core.Node {
	confirmClear := ui.AlertDialog{
		Open: func() bool { return state.clearOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeClearConfirm()
				return
			}
			state.clearOpen.Set(true)
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.ClearHistoryTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.ClearHistoryBody) },
		TestID:          "clear-confirm",
		Actions: []ui.AlertAction{
			panelAlertCancel("clear-cancel", state.closeClearConfirm),
			{
				TextFunc: func() string { return i18n.T(i18n.ClearHistoryProtected) },
				TestID:   "clear-protected",
				OnPress:  func() { state.clearHistory(false) },
			},
			{
				TextFunc: func() string { return i18n.T(i18n.ClearHistoryAll) },
				Variant:  ui.ButtonDanger,
				Role:     core.AlertDestructive,
				TestID:   "clear-all",
				OnPress:  func() { state.clearHistory(true) },
			},
		},
	}
	confirmDelete := ui.AlertDialog{
		Open: func() bool { return state.deleteOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeDeleteConfirm()
				return
			}
			state.deleteOpen.Set(true)
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.DeleteItemTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.DeleteItemDetail) },
		TestID:          "delete-confirm",
		Actions: []ui.AlertAction{
			panelAlertCancel("delete-cancel", state.closeDeleteConfirm),
			{
				TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
				Variant:  ui.ButtonDanger,
				Role:     core.AlertDestructive,
				TestID:   "delete-confirm-action",
				OnPress:  func() { state.deleteSelected() },
			},
		},
	}
	confirmDeleteGroup := ui.AlertDialog{
		Open: func() bool { return state.groupDeleteOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeGroupDeleteConfirm()
				return
			}
			state.groupDeleteOpen.Set(true)
		},
		OnClose: state.restoreSearchFocus,
		TitleFunc: func() string {
			return i18n.Tf(i18n.GroupDeleteTitle, state.groupName(state.groupDeleteID.Get()))
		},
		DescriptionFunc: func() string { return i18n.T(i18n.GroupDeleteBody) },
		TestID:          "group-delete-confirm",
		Actions: []ui.AlertAction{
			panelAlertCancel("group-delete-cancel", state.closeGroupDeleteConfirm),
			{
				TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
				Variant:  ui.ButtonDanger,
				Role:     core.AlertDestructive,
				TestID:   "group-delete-confirm-action",
				OnPress:  func() { state.deleteGroup() },
			},
		},
	}
	noteEditor := ui.Dialog{
		Open: func() bool { return state.noteOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeNoteEditor()
			}
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.NoteEditTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.NoteEditBody) },
		TestID:          "note-editor",
		Children: []core.Node{
			ui.Input{
				Value:     func() string { return state.noteText.Get() },
				OnChange:  func(value string) { state.noteText.Set(value) },
				Multiline: true,
				AutoFocus: true,
				TestID:    "note-editor-input",
				Style:     core.Style{Height: core.Pt(132), MinHeight: core.Pt(132)},
			},
		},
		Footer: []core.Node{
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.CommonCancel) },
				testID:  "note-cancel",
				variant: pillBordered,
				onPress: state.closeNoteEditor,
			}),
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.CommonSave) },
				testID:  "note-save",
				variant: pillAccent,
				onPress: state.saveNote,
			}),
		},
	}
	shortcutEditor := ui.Dialog{
		Open: func() bool { return state.shortcutOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeItemShortcutEditor()
				return
			}
			state.shortcutOpen.Set(true)
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.ItemShortcutTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.ItemShortcutDescription) },
		TestID:          "item-shortcut-editor",
		Children: []core.Node{
			itemShortcutRecorderField(cx, state.historyState, colors, dark),
			ui.Textf(
				func() string { return state.shortcutError.Get() },
				12, ui.Regular,
				func() core.Color {
					if state.shortcutError.Get() == "" {
						return core.Transparent
					}
					return colors.Danger()
				},
			),
		},
		Footer: []core.Node{
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.ItemShortcutClose) },
				testID:  "item-shortcut-cancel",
				variant: pillBordered,
				onPress: state.closeItemShortcutEditor,
			}),
			pillButton(cx, pillButtonSpec{
				text:     func() string { return i18n.T(i18n.ItemShortcutClear) },
				testID:   "item-shortcut-clear",
				variant:  pillDanger,
				disabled: func() bool { return state.shortcutValue.Get() == "" || state.shortcutSubmitting.Get() },
				onPress:  state.clearItemShortcut,
			}),
		},
	}
	return core.View{
		Style:    core.Style{Position: core.Absolute, Width: core.Pt(0), Height: core.Pt(0)},
		Children: []core.Node{confirmClear, confirmDelete, confirmDeleteGroup, noteEditor, shortcutEditor},
	}
}
