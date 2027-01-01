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

func panelDialogs(cx *core.Scope, state *panelState) core.Node {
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
		TitleFunc:       func() string { title, _ := state.deletePrompt(); return title },
		DescriptionFunc: func() string { _, detail := state.deletePrompt(); return detail },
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
	editEditor := ui.Dialog{
		Open: func() bool { return state.editOpen.Get() },
		OnOpenChange: func(open bool, reason base.Reason) {
			if open {
				state.editOpen.Set(true)
				return
			}
			// A backdrop press must not throw away edited text; Cancel still
			// closes the dialog and discards the draft.
			if reason == base.ReasonBackdropPress && state.editDirty() {
				return
			}
			state.closeEditEditor()
		},
		OnClose:   state.restoreSearchFocus,
		TitleFunc: func() string { return i18n.T(i18n.EditTitle) },
		DescriptionFunc: func() string {
			if state.editRich.Get() {
				return i18n.T(i18n.EditRichHint)
			}
			return ""
		},
		TestID: "edit-editor",
		Children: []core.Node{
			ui.Input{
				Value:     func() string { return state.editText.Get() },
				OnChange:  func(value string) { state.editText.Set(value) },
				Multiline: true,
				AutoFocus: true,
				TestID:    "edit-editor-input",
				Style:     core.Style{Height: core.Pt(240), MinHeight: core.Pt(240)},
			},
		},
		Footer: []core.Node{
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.CommonCancel) },
				testID:  "edit-cancel",
				variant: pillBordered,
				onPress: state.closeEditEditor,
			}),
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.CommonSave) },
				testID:  "edit-save",
				variant: pillAccent,
				onPress: state.saveEdit,
			}),
		},
	}
	return core.View{
		Style:    core.Style{Position: core.Absolute, Width: core.Pt(0), Height: core.Pt(0)},
		Children: []core.Node{confirmClear, confirmDelete, confirmDeleteGroup, noteEditor, editEditor, panelMoveGroupPicker(cx, state)},
	}
}
