package desktopui

import (
	"log/slog"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const itemShortcutRecorderWidth = 240

func (s *historyState) rowShortcut(id string) (string, bool) {
	for _, row := range s.rows.Get() {
		if row.ID == id {
			return row.Shortcut, true
		}
	}
	return "", false
}

func (s *historyState) openItemShortcutEditorFor(id string) {
	if id == "" || s.model == nil {
		return
	}
	value, ok := s.rowShortcut(id)
	if !ok {
		return
	}
	s.selectRow(id)
	s.stopItemShortcutCapture()
	s.shortcutTargetID.Set(id)
	s.shortcutValue.Set(value)
	s.shortcutPending.Set("")
	s.shortcutPreview.Set("")
	s.shortcutError.Set("")
	s.shortcutSubmitting.Set(false)
	s.shortcutDraft = shortcut.Recording{}
	s.shortcutOpen.Set(true)
}

func (s *historyState) closeItemShortcutEditor() {
	wasOpen := s.shortcutOpen.Get()
	s.stopItemShortcutCapture()
	s.shortcutOpen.Set(false)
	s.shortcutTargetID.Set("")
	s.shortcutValue.Set("")
	s.shortcutPending.Set("")
	s.shortcutPreview.Set("")
	s.shortcutError.Set("")
	s.shortcutSubmitting.Set(false)
	s.shortcutDraft = shortcut.Recording{}
	if wasOpen {
		s.returnFocus()
	}
}

func (s *historyState) beginItemShortcutCapture() {
	if s.model == nil || s.shortcutSubmitting.Get() || s.shortcutRecording.Get() {
		return
	}
	s.shortcutError.Set("")
	s.shortcutPreview.Set("")
	s.shortcutDraft = shortcut.Recording{}
	s.shortcutRecording.Set(true)
	s.setItemShortcutSuspended(true)
}

func (s *historyState) stopItemShortcutCapture() bool {
	if !s.shortcutRecording.Get() {
		return false
	}
	s.shortcutRecording.Set(false)
	s.shortcutDraft = shortcut.Recording{}
	s.shortcutPreview.Set("")
	s.setItemShortcutSuspended(false)
	return true
}

func (s *historyState) cancelItemShortcutCapture() {
	if !s.stopItemShortcutCapture() {
		return
	}
	if s.shortcutRef != nil {
		s.shortcutRef.Blur()
	}
}

func (s *historyState) setItemShortcutSuspended(suspended bool) {
	if s.shortcutSuspended == suspended {
		return
	}
	s.shortcutSuspended = suspended
	if s.model == nil {
		return
	}
	if notifier, ok := s.model.(shortcutsSuspendable); ok {
		notifier.SetShortcutsSuspended(suspended)
	}
}

func (s *historyState) clearItemShortcut() {
	s.submitItemShortcut("")
}

func (s *historyState) clearItemShortcutFor(id string) {
	if id == "" || s.model == nil {
		return
	}
	if value, ok := s.rowShortcut(id); ok && value == "" {
		return
	}
	s.applyItemShortcut(id, "")
}

func (s *historyState) submitItemShortcut(value string) {
	id := s.shortcutTargetID.Get()
	if id == "" || s.model == nil || s.shortcutSubmitting.Get() {
		return
	}
	s.stopItemShortcutCapture()
	s.shortcutError.Set("")
	s.shortcutPending.Set(value)
	s.shortcutSubmitting.Set(true)
	s.applyItemShortcut(id, value)
}

func (s *historyState) applyItemShortcut(id, value string) {
	ctx := s.ctx
	go func() {
		saved, err := s.model.SetShortcut(ctx, id, value)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			editorOpen := s.shortcutOpen.Get() && s.shortcutTargetID.Get() == id
			if err != nil {
				slog.Error("set desktop item shortcut", "module", "desktopui.history", "error", err)
				if editorOpen {
					s.shortcutSubmitting.Set(false)
					s.shortcutPending.Set("")
					s.shortcutError.Set(err.Error())
					s.shortcutDraft = shortcut.Recording{}
					s.shortcutPreview.Set("")
					s.shortcutRecording.Set(true)
					s.setItemShortcutSuspended(true)
				}
				s.failNotice(i18n.NoticeShortcutFailed, err)
				return
			}
			if editorOpen {
				s.closeItemShortcutEditor()
			} else if s.shortcutSubmitting.Get() && s.shortcutTargetID.Get() == id {
				s.shortcutSubmitting.Set(false)
			}
			if saved == "" {
				s.notices.success(panelNoticeID, i18n.T(i18n.NoticeShortcutCleared))
			} else {
				s.notices.success(panelNoticeID, i18n.T(i18n.NoticeShortcutSaved))
			}
			s.reload()
		})
	}()
}

func (s *historyState) itemShortcutRecorderLabel(cx *core.Scope) string {
	if s.shortcutRecording.Get() {
		if preview := s.shortcutPreview.Get(); preview != "" {
			return preview
		}
		return i18n.T(i18n.SettingsRecording)
	}
	if s.shortcutSubmitting.Get() {
		if pending := s.shortcutPending.Get(); pending != "" {
			return shortcutKeysLabel(cx, pending)
		}
		return i18n.T(i18n.SettingsShortcutIdle)
	}
	if value := s.shortcutValue.Get(); value != "" {
		return shortcutKeysLabel(cx, value)
	}
	return i18n.T(i18n.SettingsShortcutIdle)
}

func (s *historyState) itemShortcutKeyDown(cx *core.Scope, event core.KeyEvent) bool {
	if !s.shortcutRecording.Get() {
		return false
	}
	key := strings.ToLower(event.Key)
	if key == "esc" || key == "escape" {
		s.cancelItemShortcutCapture()
		return true
	}
	name := shortcutEventKeyName(cx, shortcut.ScopeGlobal, key, event.Code)
	if (key == "delete" || key == "backspace") && event.Modifiers == (core.Modifiers{}) && !shortcut.IsNumpadKey(name) {
		s.submitItemShortcut("")
		return true
	}
	s.shortcutDraft.UpdateModifiers(shortcutModifiers(event.Modifiers))
	if isShortcutModifierKey(key) {
		if value := s.shortcutDraft.CompleteFor(shortcut.ScopeGlobal); value != "" {
			s.submitItemShortcut(value)
			return true
		}
		s.shortcutPreview.Set(s.itemShortcutPreviewText(cx))
		return true
	}
	if name == "" || !shortcut.IsSupportedKey(name) || event.Repeat {
		return true
	}
	s.shortcutDraft.Press(name)
	if value := s.shortcutDraft.CompleteFor(shortcut.ScopeGlobal); value != "" {
		s.submitItemShortcut(value)
		return true
	}
	s.shortcutPreview.Set(s.itemShortcutPreviewText(cx))
	return true
}

func (s *historyState) itemShortcutKeyUp(cx *core.Scope, event core.KeyEvent) {
	if !s.shortcutRecording.Get() {
		return
	}
	key := strings.ToLower(event.Key)
	if !isShortcutModifierKey(key) {
		if name := shortcutEventKeyName(cx, shortcut.ScopeGlobal, key, event.Code); name != "" && shortcut.IsSupportedKey(name) {
			s.shortcutDraft.Release(name)
		}
	}
	s.shortcutDraft.UpdateModifiers(shortcutModifiers(event.Modifiers))
	s.shortcutPreview.Set(s.itemShortcutPreviewText(cx))
}

func (s *historyState) itemShortcutPreviewText(cx *core.Scope) string {
	key := s.shortcutDraft.Key()
	if key == "" {
		return ""
	}
	parts := append([]string{}, s.shortcutDraft.Modifiers()...)
	parts = append(parts, key)
	return shortcutKeysLabel(cx, strings.Join(parts, "+"))
}

func itemShortcutRecorderField(cx *core.Scope, state *historyState, colors ui.Colors, dark bool) core.Node {
	recording := func() bool { return state.shortcutRecording.Get() }
	active := func() bool {
		return recording() || state.shortcutSubmitting.Get() || state.shortcutValue.Get() != ""
	}
	field := core.View{
		TestID:    "item-shortcut-recorder",
		Ref:       state.shortcutRef,
		Disabled:  func() bool { return state.shortcutSubmitting.Get() },
		Focusable: func() bool { return !state.shortcutSubmitting.Get() },
		Style: core.Style{
			FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pct(100),
			Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 8),
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { return state.itemShortcutRecorderLabel(cx) },
				MaxLines:    1,
				Style:       core.Style{FontSize: 13, FontWeight: ui.Regular},
				StyleFunc: func() core.Style {
					color := colors.Muted()
					if active() {
						if !recording() || state.shortcutPreview.Get() != "" {
							color = blueTint(dark)
						}
					}
					return core.Style{FontSize: 13, FontWeight: ui.Regular, Color: color}
				},
			},
		},
		OnPress: func(core.PressEvent) {
			if state.shortcutSubmitting.Get() {
				return
			}
			state.beginItemShortcutCapture()
			if state.shortcutRef != nil {
				state.shortcutRef.Focus()
			}
		},
		OnFocus: func() {
			if !state.shortcutSubmitting.Get() {
				state.beginItemShortcutCapture()
			}
		},
		OnBlur: func() { state.stopItemShortcutCapture() },
		OnKeyDown: func(event core.KeyEvent) bool {
			return state.itemShortcutKeyDown(cx, event)
		},
		OnKeyUp: func(event core.KeyEvent) { state.itemShortcutKeyUp(cx, event) },
	}
	return core.View{
		Style: core.Style{
			Width: core.Pt(itemShortcutRecorderWidth), Height: core.Pt(shortcutRecorderHeight),
			Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 3),
			CornerRadius: 7, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
		},
		StyleFunc: func() core.Style {
			border := colors.Border()
			if recording() {
				border = blueTint(dark)
			}
			return core.Style{
				Width: core.Pt(itemShortcutRecorderWidth), Height: core.Pt(shortcutRecorderHeight),
				Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 3),
				CornerRadius: 7, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
				Background: colors.Raised(), BorderColor: border,
			}
		},
		Children: []core.Node{field},
	}
}
