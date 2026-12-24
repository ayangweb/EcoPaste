package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	shortcutOpenClipboardPath  = "shortcuts.openClipboard"
	shortcutOpenPreferencePath = "shortcuts.openPreference"
	shortcutRecorderWidth      = 128
	shortcutRecorderHeight     = 28
)

type shortcutsSuspendable interface {
	SetShortcutsSuspended(bool)
}

func shortcutSettingsPage(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	rule := settingsHelp{key: i18n.SettingsShortcutRuleWindows}
	clipboardHelp := rule
	clipboardHelp.id = "settings-info-shortcut-clipboard"
	preferenceHelp := rule
	preferenceHelp.id = "settings-info-shortcut-preference"
	global := settingsSection(cx, output, i18n.T(i18n.SettingsShortcutsGlobal), &settingsHelp{
		key: i18n.SettingsShortcutsGlobalNote,
		id:  "settings-info-shortcuts-global",
	},
		settingsInfoRow(cx, output, i18n.T(i18n.SettingsOpenClipboard), clipboardHelp,
			shortcutRecorder(cx, state, shortcutOpenClipboardPath, "clipboard", values.OpenClipboardShortcut, i18n.SettingsShortcutIdle, output, dark, disabled)),
		settingsInfoRow(cx, output, i18n.T(i18n.SettingsOpenPreference), preferenceHelp,
			shortcutRecorder(cx, state, shortcutOpenPreferencePath, "preference", values.OpenPreferenceShortcut, i18n.SettingsShortcutIdle, output, dark, disabled)),
	)
	rows := make([]core.Node, 0, len(shortcut.AppActions()))
	for _, action := range shortcut.AppActions() {
		action := action
		id := action.ID
		value, ok := values.AppShortcuts[id]
		if !ok {
			value = presentation.AppShortcutValue{Default: shortcut.DefaultBinding(action, false)}
		}
		path := shortcut.AppActionPath(id)
		if action.Customizable {
			rows = append(rows, ui.FormRow{
				Title:    i18n.T(action.Label),
				Disabled: disabled,
				Control:  shortcutRecorder(cx, state, path, "app-"+id, value.Binding, i18n.SettingsShortcutsDisabled, output, dark, disabled),
			})
			continue
		}
		rows = append(rows, ui.FormRow{
			Title:  i18n.T(action.Label),
			Detail: appShortcutFixedHint(cx, action, value.Default),
			Control: ui.Switch{
				Checked:  func() bool { return value.Enabled },
				Disabled: disabled,
				OnChange: func(on bool) { apply(path, on) },
				TestID:   "settings-app-shortcut-" + id,
			},
		})
	}
	app := settingsSection(cx, output, i18n.T(i18n.SettingsShortcutsApp), &settingsHelp{
		key: i18n.SettingsShortcutsAppNote,
		id:  "settings-info-shortcuts-app",
	}, rows...)
	return []core.Node{global, app}
}

// appShortcutFixedHint names the key a switch-only action uses. Customizable
// actions show their recorded key in the recorder instead.
func appShortcutFixedHint(cx *core.Scope, action shortcut.AppAction, def string) string {
	if action.ID == "pasteNth" {
		return numberRangeLabel(cx)
	}
	return cx.KeyLabel(shortcut.NSGoKey(def))
}

func shortcutRecorder(cx *core.Scope, state *settingsState, path, testSuffix, value string, empty i18n.Key, output ui.Colors, dark bool, disabled func() bool) core.Node {
	ref := state.shortcutRef(path)
	recording := func() bool { return state.shortcutTarget.Get() == path }
	field := core.View{
		Ref:       ref,
		TestID:    "settings-shortcut-" + testSuffix,
		Focusable: func() bool { return !disabled() },
		OnPress: func(core.PressEvent) {
			if disabled() {
				return
			}
			state.beginShortcut(path)
			if ref != nil {
				ref.Focus()
			}
		},
		OnFocus: func() { state.beginShortcut(path) },
		OnBlur:  func() { state.stopShortcutCapture(path) },
		OnKeyDown: func(event core.KeyEvent) bool {
			return state.shortcutKeyDown(cx, path, event)
		},
		OnKeyUp: func(event core.KeyEvent) { state.shortcutKeyUp(cx, path, event) },
		Style: core.Style{
			FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pct(100),
			Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 8),
		},
		Children: []core.Node{
			ui.Textf(
				func() string { return state.shortcutLabel(cx, path, value, empty) },
				13, ui.Regular,
				func() core.Color {
					if recording() && state.shortcutPreview.Get() == "" {
						return output.Muted()
					}
					if recording() || value != "" {
						return blueTint(dark)
					}
					return output.Muted()
				},
			),
		},
	}
	var clear core.Node
	if state.readOnly || disabled() {
		clear = core.View{}
	} else {
		clear = core.View{
			StyleFunc: func() core.Style {
				if value == "" || recording() {
					return core.Style{Display: core.DisplayNone}
				}
				return core.Style{Display: core.DisplayFlex}
			},
			Children: []core.Node{
				panelIconButton(cx, iconButtonSpec{
					icon:       iconCircleX,
					staticIcon: true,
					label:      func() string { return i18n.T(i18n.SettingsShortcutClear) },
					testID:     "settings-shortcut-clear-" + testSuffix,
					size:       22,
					tint:       func() core.Color { return output.Muted() },
					tooltip:    func() string { return i18n.T(i18n.SettingsShortcutClearHelp) },
					onPress:    func() { state.submitShortcut(path, "") },
				}),
			},
		}
	}
	return core.View{
		Style: core.Style{
			Width: core.Pt(shortcutRecorderWidth), Height: core.Pt(shortcutRecorderHeight),
			Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 3),
			CornerRadius: 7, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
		},
		StyleFunc: func() core.Style {
			background := output.Raised()
			border := output.Border()
			if recording() {
				border = blueTint(dark)
			}
			return core.Style{
				Width: core.Pt(shortcutRecorderWidth), Height: core.Pt(shortcutRecorderHeight),
				Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 3),
				CornerRadius: 7, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
				Background: background, BorderColor: border,
			}
		},
		Children: []core.Node{field, clear},
	}
}

func (s *settingsState) shortcutRef(path string) *core.Ref {
	ref, ok := s.shortcutRefs[path]
	if !ok {
		ref = new(core.Ref)
		s.shortcutRefs[path] = ref
	}
	return ref
}

func (s *settingsState) beginShortcut(path string) {
	if s.readOnly || s.shortcutTarget.Get() == path {
		return
	}
	s.shortcutPreview.Set("")
	s.shortcutDraft = shortcut.Recording{}
	s.notices.dismiss(settingsApplyNoticeID)
	s.shortcutTarget.Set(path)
	s.setShortcutSuspended(true)
}

func (s *settingsState) stopShortcutCapture(path string) bool {
	if s.shortcutTarget.Get() != path {
		return false
	}
	s.shortcutTarget.Set("")
	s.shortcutDraft = shortcut.Recording{}
	s.shortcutPreview.Set("")
	s.setShortcutSuspended(false)
	return true
}

func (s *settingsState) cancelShortcut(path string) {
	if !s.stopShortcutCapture(path) {
		return
	}
	s.notices.dismiss(settingsApplyNoticeID)
	if ref := s.shortcutRefs[path]; ref != nil {
		ref.Blur()
	}
}

// cancelActiveShortcut releases the global shortcut suspension when the
// settings page or window stops owning the recording session.
func (s *settingsState) cancelActiveShortcut() {
	if target := s.shortcutTarget.Get(); target != "" {
		s.cancelShortcut(target)
	}
}

func (s *settingsState) setShortcutSuspended(suspended bool) {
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

func (s *settingsState) shortcutValue(path string) string {
	values := s.values.Get()
	if path == shortcutOpenClipboardPath {
		return values.OpenClipboardShortcut
	}
	return values.OpenPreferenceShortcut
}

func (s *settingsState) submitShortcut(path, value string) {
	if path == shortcutOpenClipboardPath || path == shortcutOpenPreferencePath {
		otherPath := shortcutOpenPreferencePath
		if path == shortcutOpenPreferencePath {
			otherPath = shortcutOpenClipboardPath
		}
		other := s.shortcutValue(otherPath)
		if value != "" && other != "" && shortcut.Same(shortcut.NSGoKey(value), shortcut.NSGoKey(other)) {
			s.shortcutDraft = shortcut.Recording{}
			s.shortcutPreview.Set("")
			s.notices.failure(settingsApplyNoticeID, i18n.T(i18n.ShortcutInUse))
			return
		}
	}
	s.notices.dismiss(settingsApplyNoticeID)
	if s.stopShortcutCapture(path) {
		if ref := s.shortcutRefs[path]; ref != nil {
			ref.Blur()
		}
	}
	s.apply(path, value)
}

func (s *settingsState) shortcutKeyDown(cx *core.Scope, path string, event core.KeyEvent) bool {
	if s.shortcutTarget.Get() != path {
		return false
	}
	key := strings.ToLower(event.Key)
	if key == "esc" || key == "escape" {
		s.cancelShortcut(path)
		return true
	}
	// Delete and Backspace without modifiers clear the recorded shortcut, as
	// on macOS; with a modifier they are ordinary keys that can be recorded.
	if (key == "delete" || key == "backspace") && event.Modifiers == (core.Modifiers{}) {
		s.submitShortcut(path, "")
		return true
	}
	s.shortcutDraft.UpdateModifiers(shortcutModifiers(event.Modifiers))
	if isShortcutModifierKey(key) {
		if value := s.shortcutDraft.Complete(); value != "" {
			s.submitShortcut(path, value)
			return true
		}
		s.shortcutPreview.Set(s.shortcutPreviewText(cx))
		return true
	}
	name := shortcutEventKeyName(key)
	if name == "" || !shortcut.IsSupportedKey(name) || event.Repeat {
		return true
	}
	s.shortcutDraft.Press(name)
	if value := s.shortcutDraft.Complete(); value != "" {
		s.submitShortcut(path, value)
		return true
	}
	s.shortcutPreview.Set(s.shortcutPreviewText(cx))
	return true
}

func (s *settingsState) shortcutKeyUp(cx *core.Scope, path string, event core.KeyEvent) {
	if s.shortcutTarget.Get() != path {
		return
	}
	key := strings.ToLower(event.Key)
	if !isShortcutModifierKey(key) {
		if name := shortcutEventKeyName(key); name != "" && shortcut.IsSupportedKey(name) {
			s.shortcutDraft.Release(name)
		}
	}
	s.shortcutDraft.UpdateModifiers(shortcutModifiers(event.Modifiers))
	s.shortcutPreview.Set(s.shortcutPreviewText(cx))
}

func (s *settingsState) shortcutLabel(cx *core.Scope, path, value string, empty i18n.Key) string {
	if s.shortcutTarget.Get() == path {
		if preview := s.shortcutPreview.Get(); preview != "" {
			return preview
		}
		return i18n.T(i18n.SettingsRecording)
	}
	if value != "" {
		return cx.KeyLabel(shortcut.NSGoKey(value))
	}
	return i18n.T(empty)
}

func (s *settingsState) shortcutPreviewText(cx *core.Scope) string {
	key := s.shortcutDraft.Key()
	if key == "" {
		return ""
	}
	parts := append([]string{}, s.shortcutDraft.Modifiers()...)
	parts = append(parts, key)
	return cx.KeyLabel(shortcut.NSGoKey(strings.Join(parts, "+")))
}

func shortcutModifiers(modifiers core.Modifiers) []string {
	held := make([]string, 0, 4)
	if modifiers.Platform {
		held = append(held, "command")
	}
	if modifiers.Control {
		held = append(held, "control")
	}
	if modifiers.Alt {
		held = append(held, "alt")
	}
	if modifiers.Shift {
		held = append(held, "shift")
	}
	return held
}

func isShortcutModifierKey(key string) bool {
	switch key {
	case "shift", "ctrl", "control", "alt", "option", "meta", "command", "win", "super", "os":
		return true
	}
	return false
}

func shortcutEventKeyName(key string) string {
	switch key {
	case "up", "arrowup":
		return "arrowup"
	case "down", "arrowdown":
		return "arrowdown"
	case "left", "arrowleft":
		return "arrowleft"
	case "right", "arrowright":
		return "arrowright"
	case "esc", "escape":
		return "esc"
	case "return":
		return "enter"
	}
	return key
}
