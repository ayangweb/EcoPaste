package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	shortcutRecorderWidth  = 128
	shortcutRecorderHeight = 28
)

type shortcutsSuspendable interface {
	SetShortcutsSuspended(bool)
}

func desktopShortcutTitleKey(action string) i18n.Key {
	switch shortcut.Action(action) {
	case shortcut.OpenClipboard:
		return i18n.SettingsOpenClipboard
	case shortcut.OpenPreference:
		return i18n.SettingsOpenPreference
	case shortcut.Paste:
		return i18n.SettingsShortcutPaste
	case shortcut.PasteNth:
		return i18n.SettingsShortcutPasteNth
	case shortcut.Preview:
		return i18n.SettingsShortcutPreview
	case shortcut.Copy:
		return i18n.SettingsShortcutCopy
	case shortcut.CopyPlain:
		return i18n.SettingsShortcutCopyPlain
	case shortcut.Edit:
		return i18n.SettingsShortcutEdit
	case shortcut.Open:
		return i18n.SettingsShortcutOpen
	case shortcut.Favorite:
		return i18n.SettingsShortcutFavorite
	case shortcut.Pin:
		return i18n.SettingsShortcutPin
	case shortcut.Note:
		return i18n.SettingsShortcutNote
	case shortcut.MoveToGroup:
		return i18n.SettingsShortcutMoveToGroup
	case shortcut.Delete:
		return i18n.SettingsShortcutDelete
	case shortcut.MoveUp:
		return i18n.SettingsShortcutMoveUp
	case shortcut.MoveDown:
		return i18n.SettingsShortcutMoveDown
	case shortcut.PreviousCollection:
		return i18n.SettingsShortcutPreviousCollection
	case shortcut.NextCollection:
		return i18n.SettingsShortcutNextCollection
	case shortcut.JumpFirst:
		return i18n.SettingsShortcutJumpFirst
	case shortcut.JumpLast:
		return i18n.SettingsShortcutJumpLast
	case shortcut.PageUp:
		return i18n.SettingsShortcutPageUp
	case shortcut.PageDown:
		return i18n.SettingsShortcutPageDown
	case shortcut.Search:
		return i18n.SettingsShortcutSearch
	case shortcut.PinWindow:
		return i18n.SettingsShortcutPinWindow
	case shortcut.NewGroup:
		return i18n.SettingsShortcutNewGroup
	case shortcut.ShortcutHelp:
		return i18n.SettingsShortcutHelpAction
	case shortcut.Close:
		return i18n.SettingsShortcutClose
	}
	return ""
}

func desktopShortcutTestSuffix(item presentation.SettingsShortcut) string {
	switch shortcut.Action(item.Action) {
	case shortcut.OpenClipboard:
		return "clipboard"
	case shortcut.OpenPreference:
		return "preference"
	}
	if item.Window {
		return "window-" + item.Action
	}
	return item.Action
}

func shortcutSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool) []core.Node {
	items := values.Shortcuts
	if len(items) == 0 {
		items = presentation.BuildSettingsShortcuts(settings.Default().Shortcuts)
	}
	var globalRows, windowRows []core.Node
	for _, item := range items {
		row := shortcutSettingRow(cx, state, item, output, dark, disabled)
		if item.Window {
			windowRows = append(windowRows, row)
		} else {
			globalRows = append(globalRows, row)
		}
	}
	if values.WinVAvailable {
		globalRows = append(globalRows, settingsInfoRow(cx, output, i18n.T(i18n.SettingsWinV),
			settingsHelp{key: i18n.SettingsWinVHelp, id: "settings-info-shortcut-win-v"},
			ui.Switch{
				Checked:  func() bool { return values.WinV },
				Disabled: disabled,
				OnChange: func(on bool) { state.apply(presentation.WinVPath, on) },
				TestID:   "settings-shortcut-win-v",
			}))
	}
	return []core.Node{
		settingsSection(cx, output, i18n.T(i18n.SettingsShortcutsGlobal), &settingsHelp{
			key: i18n.SettingsShortcutRuleWindows,
			id:  "settings-info-shortcuts-global",
		}, globalRows...),
		settingsSection(cx, output, i18n.T(i18n.SettingsShortcutsWindow), &settingsHelp{
			key: i18n.SettingsShortcutRuleWindowWindows,
			id:  "settings-info-shortcuts-window",
		}, windowRows...),
	}
}

func shortcutSettingRow(cx *core.Scope, state *settingsState, item presentation.SettingsShortcut, output ui.Colors, dark bool, disabled func() bool) core.Node {
	titleKey := desktopShortcutTitleKey(item.Action)
	suffix := desktopShortcutTestSuffix(item)
	toggle := ui.Switch{
		Checked:  func() bool { return item.Enabled },
		Disabled: disabled,
		TestID:   "settings-shortcut-enabled-" + suffix,
		LabelFunc: func() string {
			return i18n.T(titleKey)
		},
		OnChange: func(on bool) { state.apply(item.Path+".enabled", on) },
	}
	return ui.FormRow{
		Title:    i18n.T(titleKey),
		Disabled: disabled,
		Control: core.View{
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
			Children: []core.Node{shortcutRecorder(cx, state, item, output, dark, disabled), toggle},
		},
	}
}

func shortcutRecorder(cx *core.Scope, state *settingsState, item presentation.SettingsShortcut, output ui.Colors, dark bool, disabled func() bool) core.Node {
	path := item.Path
	suffix := desktopShortcutTestSuffix(item)
	recording := func() bool { return state.shortcutTarget.Get() == path }

	field := core.View{
		TestID:   "settings-shortcut-" + suffix,
		Disabled: func() bool { return !item.Customizable || disabled() },
		Style: core.Style{
			FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pct(100),
			Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 8),
		},
		Children: []core.Node{
			uiTextf(
				func() string { return shortcutRecorderLabel(cx, state, item) },
				13, ui.Regular,
				func() core.Color {
					if recording() {
						if state.shortcutPreview.Get() == "" {
							return output.Muted()
						}
						return blueTint(dark)
					}
					if item.Customizable && item.Enabled && item.Keys != "" {
						return blueTint(dark)
					}
					return output.Muted()
				},
			),
		},
	}
	if item.Customizable {
		ref := state.shortcutRef(path)
		field.Ref = ref
		field.Focusable = func() bool { return !disabled() }
		field.OnPress = func(core.PressEvent) {
			if disabled() {
				return
			}
			state.beginShortcut(path)
			if ref != nil {
				ref.Focus()
			}
		}
		field.OnFocus = func() { state.beginShortcut(path) }
		field.OnBlur = func() { state.stopShortcutCapture(path) }
		field.OnKeyDown = func(event core.KeyEvent) bool {
			return state.shortcutKeyDown(cx, path, event)
		}
		field.OnKeyUp = func(event core.KeyEvent) { state.shortcutKeyUp(cx, path, event) }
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
			if !item.Customizable {
				background = output.Background()
			}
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
		Children: []core.Node{field},
	}
}

func shortcutRecorderLabel(cx *core.Scope, state *settingsState, item presentation.SettingsShortcut) string {
	if state.shortcutTarget.Get() == item.Path {
		if preview := state.shortcutPreview.Get(); preview != "" {
			return preview
		}
		return i18n.T(i18n.SettingsRecording)
	}
	if item.Keys == "" {
		return i18n.T(i18n.SettingsShortcutIdle)
	}
	if shortcut.Action(item.Action) == shortcut.PasteNth {
		return numberRangeLabel(cx)
	}
	return shortcutKeysLabel(cx, item.Keys)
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

// dismissShortcutOutside ends the active recording when a mouse button goes
// down outside every shortcut recorder, matching clicking away from a field.
// Pressing another recorder keeps the session suspended until that recorder
// takes it over, avoiding a release and re-register of the global shortcuts.
func (s *settingsState) dismissShortcutOutside(point core.Point) {
	target := s.shortcutTarget.Get()
	if target == "" {
		return
	}
	for _, ref := range s.shortcutRefs {
		if ref != nil {
			if _, inside := ref.HitTest(point); inside {
				return
			}
		}
	}
	s.cancelShortcut(target)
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

func (s *settingsState) submitShortcut(path, value string) {
	if value != "" && presentation.ShortcutInUse(s.values.Get().Shortcuts, path, value) {
		s.shortcutDraft = shortcut.Recording{}
		s.shortcutPreview.Set("")
		s.notices.failure(settingsApplyNoticeID, i18n.T(i18n.ShortcutInUse))
		return
	}
	s.notices.dismiss(settingsApplyNoticeID)
	if s.stopShortcutCapture(path) {
		if ref := s.shortcutRefs[path]; ref != nil {
			ref.Blur()
		}
	}
	s.apply(path, value)
}

func (s *settingsState) shortcutScope(path string) shortcut.Scope {
	if item, ok := presentation.SettingsShortcutByPath(s.values.Get().Shortcuts, path); ok && item.Window {
		return shortcut.ScopeWindow
	}
	return shortcut.ScopeGlobal
}

func (s *settingsState) shortcutKeyDown(cx *core.Scope, path string, event core.KeyEvent) bool {
	if s.shortcutTarget.Get() != path {
		return false
	}
	item, ok := presentation.SettingsShortcutByPath(s.values.Get().Shortcuts, path)
	if !ok || !item.Customizable {
		s.cancelShortcut(path)
		return true
	}
	scope := s.shortcutScope(path)
	key := strings.ToLower(event.Key)
	if (key == "esc" || key == "escape") && event.Modifiers == (core.Modifiers{}) {
		s.cancelShortcut(path)
		return true
	}
	name := shortcutEventKeyName(cx, scope, key, event.Code)
	// Delete and Backspace without modifiers clear a global shortcut, as on
	// macOS; window shortcuts can record them as standalone keys. A keypad
	// Delete/Decimal key is a numpad key, not a clear action.
	if scope == shortcut.ScopeGlobal && (key == "delete" || key == "backspace") && event.Modifiers == (core.Modifiers{}) && !shortcut.IsNumpadKey(name) {
		s.submitShortcut(path, "")
		return true
	}
	s.shortcutDraft.UpdateModifiers(shortcutModifiers(event.Modifiers))
	if isShortcutModifierKey(key) {
		if value := s.shortcutDraft.CompleteFor(scope); value != "" {
			s.submitShortcut(path, value)
			return true
		}
		s.shortcutPreview.Set(s.shortcutPreviewText(cx))
		return true
	}
	if name == "" || !shortcut.IsSupportedKey(name) || event.Repeat {
		return true
	}
	s.shortcutDraft.Press(name)
	if value := s.shortcutDraft.CompleteFor(scope); value != "" {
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
		if name := shortcutEventKeyName(cx, s.shortcutScope(path), key, event.Code); name != "" && shortcut.IsSupportedKey(name) {
			s.shortcutDraft.Release(name)
		}
	}
	s.shortcutDraft.UpdateModifiers(shortcutModifiers(event.Modifiers))
	s.shortcutPreview.Set(s.shortcutPreviewText(cx))
}

func (s *settingsState) shortcutPreviewText(cx *core.Scope) string {
	key := s.shortcutDraft.Key()
	if key == "" {
		return ""
	}
	parts := append([]string{}, s.shortcutDraft.Modifiers()...)
	parts = append(parts, key)
	return shortcutKeysLabel(cx, strings.Join(parts, "+"))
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

func shortcutEventKeyName(cx *core.Scope, scope shortcut.Scope, key, code string) string {
	if scope == shortcut.ScopeGlobal && cx != nil && cx.Env().OS() == core.OSWindows {
		if name, ok := shortcut.NumpadCodeKey(code); ok {
			return name
		}
	}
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

var numpadKeyLabels = map[string]string{
	"numpad0":        "Num0",
	"numpad1":        "Num1",
	"numpad2":        "Num2",
	"numpad3":        "Num3",
	"numpad4":        "Num4",
	"numpad5":        "Num5",
	"numpad6":        "Num6",
	"numpad7":        "Num7",
	"numpad8":        "Num8",
	"numpad9":        "Num9",
	"numpadadd":      "Num+",
	"numpadsubtract": "Num-",
	"numpadmultiply": "Num*",
	"numpaddivide":   "Num/",
	"numpaddecimal":  "Num.",
}

func shortcutKeysLabel(cx *core.Scope, value string) string {
	normalized := shortcut.NSGoKey(value)
	if normalized == "" {
		return ""
	}
	label := cx.KeyLabel(normalized)
	parts := strings.Split(normalized, "+")
	key := parts[len(parts)-1]
	if display, ok := numpadKeyLabels[key]; ok {
		return strings.Replace(label, strings.ToUpper(key), display, 1)
	}
	return label
}
