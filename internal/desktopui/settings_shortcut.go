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
	shortcutRecorderWidth  = 128
	shortcutRecorderHeight = 28
	shortcutResetSize      = 24
	shortcutControlGap     = 6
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

	globalRows := make([]core.Node, 0, len(shortcut.GlobalActions()))
	for _, action := range shortcut.GlobalActions() {
		action := action
		help := clipboardHelp
		suffix := "clipboard"
		if action.ID == shortcut.GlobalOpenPreference {
			help = preferenceHelp
			suffix = "preference"
		}
		value := shortcutValueFor(values.Shortcuts, action)
		globalRows = append(globalRows, settingsInfoRow(cx, output, i18n.T(action.Label), help,
			shortcutControls(cx, state, action, value, suffix, output, dark, disabled, apply)))
	}
	global := settingsSection(cx, output, i18n.T(i18n.SettingsShortcutsGlobal), &settingsHelp{
		key: i18n.SettingsShortcutsGlobalNote,
		id:  "settings-info-shortcuts-global",
	}, globalRows...)

	appRows := make([]core.Node, 0, len(shortcut.AppActions()))
	for _, action := range shortcut.AppActions() {
		action := action
		value := shortcutValueFor(values.Shortcuts, action)
		appRows = append(appRows, ui.FormRow{
			Title:    i18n.T(action.Label),
			Disabled: disabled,
			Control:  shortcutControls(cx, state, action, value, "app-"+action.ID, output, dark, disabled, apply),
		})
	}
	app := settingsSection(cx, output, i18n.T(i18n.SettingsShortcutsApp), &settingsHelp{
		key: i18n.SettingsShortcutsAppNote,
		id:  "settings-info-shortcuts-app",
	}, appRows...)
	return []core.Node{global, app}
}

// shortcutControls builds the shared row tail: binding recorder (read-only for
// fixed actions), reset button and enable switch.
func shortcutControls(cx *core.Scope, state *settingsState, action shortcut.Action, value shortcut.Value, suffix string, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) core.Node {
	recorder := shortcutRecorder(cx, state, action, value, suffix, output, dark, disabled)
	resetDisabled := func() bool { return disabled() || !shortcutResetAvailable(value) }
	reset := panelIconButton(cx, iconButtonSpec{
		icon:       iconReset,
		staticIcon: true,
		label:      func() string { return i18n.T(i18n.SettingsShortcutReset) },
		testID:     "settings-shortcut-reset-" + suffix,
		size:       shortcutResetSize,
		disabled:   resetDisabled,
		tint:       func() core.Color { return output.Muted() },
		tooltip:    func() string { return i18n.T(i18n.SettingsShortcutResetHelp) },
		onPress: func() {
			if resetDisabled() {
				return
			}
			apply(shortcut.ActionResetPath(action.ID), true)
		},
	})
	toggle := ui.Switch{
		Checked:  func() bool { return value.Enabled },
		Disabled: disabled,
		OnChange: func(on bool) { apply(shortcut.ActionEnabledPath(action.ID), on) },
		TestID:   "settings-shortcut-toggle-" + suffix,
	}
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        shortcutControlGap,
		},
		Children: []core.Node{recorder, reset, toggle},
	}
}

func shortcutResetAvailable(value shortcut.Value) bool {
	return !value.Enabled || value.Custom
}

func shortcutRecorder(cx *core.Scope, state *settingsState, action shortcut.Action, value shortcut.Value, testSuffix string, output ui.Colors, dark bool, disabled func() bool) core.Node {
	path := shortcut.ActionPath(action.ID)
	editable := action.Customizable
	var ref *core.Ref
	if editable {
		ref = state.shortcutRef(path)
	} else {
		ref = state.shortcutRef(path)
	}
	recording := func() bool { return editable && state.shortcutTarget.Get() == path }
	field := core.View{
		Ref:       ref,
		TestID:    "settings-shortcut-" + testSuffix,
		Focusable: func() bool { return editable && !disabled() },
		OnPress: func(core.PressEvent) {
			if !editable || disabled() {
				return
			}
			state.beginShortcut(path)
			if ref != nil {
				ref.Focus()
			}
		},
		OnFocus: func() {
			if editable && !disabled() {
				state.beginShortcut(path)
			}
		},
		OnBlur: func() {
			if editable {
				state.stopShortcutCapture(path)
			}
		},
		OnKeyDown: func(event core.KeyEvent) bool {
			if !editable || disabled() {
				return false
			}
			return state.shortcutKeyDown(cx, path, event)
		},
		OnKeyUp: func(event core.KeyEvent) {
			if editable {
				state.shortcutKeyUp(cx, path, event)
			}
		},
		Style: core.Style{
			FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pct(100),
			Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 8),
		},
		Children: []core.Node{
			ui.Textf(
				func() string { return state.shortcutLabel(cx, action, value.Binding, path) },
				13, ui.Regular,
				func() core.Color {
					if recording() {
						if state.shortcutPreview.Get() == "" {
							return output.Muted()
						}
						return blueTint(dark)
					}
					if !editable || !value.Enabled || value.Binding == "" {
						return output.Muted()
					}
					return blueTint(dark)
				},
			),
		},
	}
	node := core.View{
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
		Children: []core.Node{field},
	}
	if editable {
		return node
	}
	return ui.Tooltip{
		TextFunc:  func() string { return i18n.T(i18n.ShortcutFixed) },
		Placement: core.PlaceBottom,
		Trigger:   node,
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
	action, op, ok := shortcut.ParsePath(path)
	if !ok || op != shortcut.OpBinding || !action.Customizable {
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

// shortcutConflict reports whether binding is already used by another enabled
// action, including the whole pasteNth digit family.
func shortcutConflict(values map[string]shortcut.Value, id, binding string) bool {
	for _, action := range shortcut.Actions() {
		if action.ID == id {
			continue
		}
		value := shortcutValueFor(values, action)
		if !value.Enabled || value.Binding == "" {
			continue
		}
		if shortcut.ActionMatches(action.ID, value.Binding, binding) {
			return true
		}
	}
	return false
}

func (s *settingsState) submitShortcut(path, value string) {
	action, op, ok := shortcut.ParsePath(path)
	if !ok || op != shortcut.OpBinding || !action.Customizable {
		return
	}
	if combo, err := shortcut.NormalizeBinding(value); err == nil && combo != "" {
		values := s.values.Get().Shortcuts
		if shortcutConflict(values, action.ID, combo) {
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
	action, op, ok := shortcut.ParsePath(path)
	if !ok || op != shortcut.OpBinding || !action.Customizable {
		return false
	}
	key := strings.ToLower(event.Key)
	if key == "esc" || key == "escape" {
		s.cancelShortcut(path)
		return true
	}
	// Plain Delete/Backspace are ignored; disabling an action uses its switch.
	if (key == "delete" || key == "backspace") && event.Modifiers == (core.Modifiers{}) {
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

func (s *settingsState) shortcutLabel(cx *core.Scope, action shortcut.Action, binding, path string) string {
	if action.Customizable && s.shortcutTarget.Get() == path {
		if preview := s.shortcutPreview.Get(); preview != "" {
			return preview
		}
		return i18n.T(i18n.SettingsRecording)
	}
	if action.ID == "pasteNth" {
		return numberRangeLabel(cx)
	}
	if binding == "" {
		binding = shortcut.DefaultBinding(action, false)
	}
	return cx.KeyLabel(shortcut.NSGoKey(binding))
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
