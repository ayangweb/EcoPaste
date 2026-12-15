//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	soundControlGap    = 8.0
	soundPopupMaxWidth = 144.0
	soundImport        = "import"
	soundRemove        = "remove"
)

type soundPicker struct {
	path    string
	preview objc.ID
	get     func(presentation.SettingsValues) presentation.SoundSettings
}

var chooseSoundFile = func(parent objc.ID, completion func(string, bool)) {
	presentFilePanel(filePanelRequest{
		title:      i18n.T(i18n.SettingsSoundChoose),
		extensions: presentation.SoundFileExtensions(),
		parent:     parent,
	}, completion)
}

func (v *SettingsView) addSoundRow(document objc.ID, y float64, title, previewTitle i18n.Key, path string, get func(presentation.SettingsValues) presentation.SoundSettings) {
	v.addSwitchControl(document, y, title, path+".enabled", func(s presentation.SettingsValues) bool { return get(s).Enabled })
	preview := v.addSettingsButton(document, 0, y+(settingsRowHeight-settingsControlHeight)/2, settingsButtonSpec{
		Title:     i18n.SettingsSoundPreview,
		Action:    "previewSoundPressed:",
		Variant:   settingsButtonOutline,
		A11y:      previewTitle,
		RightEdge: settingsContentX + settingsContentWidth - settingsRowInset - settingsSwitchWidth - soundControlGap,
	})
	field := v.addPopup(document, y, title, path+".effect", soundChoices(""),
		func(s presentation.SettingsValues) string { return get(s).Effect })
	field.sound = &soundPicker{path: path, preview: preview, get: get}
	preview.Send(sel("setTag:"), send[int64](field.control, sel("tag")))
	preview.Send(sel("setHidden:"), true)
	field.control.Send(sel("setHidden:"), true)
	v.layoutPopup(field)
}

func soundChoices(customName string) []settingsOption {
	choices := []settingsOption{
		{Key: i18n.SettingsSoundTap, Value: "tap"},
		{Key: i18n.SettingsSoundDrop, Value: "drop"},
		{Key: i18n.SettingsSoundChime, Value: "chime"},
	}
	if customName == "" {
		return append(choices, settingsOption{Value: popupSeparator}, settingsOption{Key: i18n.SettingsSoundImport, Value: soundImport})
	}
	return append(choices,
		settingsOption{Title: customName, Value: "custom"},
		settingsOption{Value: popupSeparator},
		settingsOption{Key: i18n.SettingsSoundReplace, Value: soundImport},
		settingsOption{Key: i18n.SettingsSoundRemove, Value: soundRemove},
	)
}

func (v *SettingsView) applySoundPicker(field *settingsField, values presentation.SettingsValues) {
	previous := field.sound.get(v.lastValues)
	next := field.sound.get(values)
	if next.Enabled != previous.Enabled {
		field.control.Send(sel("setHidden:"), !next.Enabled)
		field.sound.preview.Send(sel("setHidden:"), !next.Enabled)
	}
	if next.CustomName != previous.CustomName {
		field.choices = soundChoices(next.CustomName)
		v.populatePopup(field, next.Effect)
	}
	if next.CustomName != previous.CustomName || next.Effect != previous.Effect {
		var tooltip objc.ID
		if next.Effect == "custom" {
			tooltip = nsString(next.CustomName)
		}
		field.control.Send(sel("setToolTip:"), tooltip)
	}
}

func (v *SettingsView) handleSoundCommand(field *settingsField, command string) bool {
	current := field.sound.get(v.lastValues)
	ignore := !current.Enabled || command == popupSeparator
	if !ignore && command != soundImport && command != soundRemove {
		return false
	}
	// Commands temporarily become the selected item. Restore the saved choice
	// before the modal picker runs, including when the user cancels.
	selectPopup(field, current.Effect)
	v.layoutPopup(field)
	if ignore {
		return true
	}
	if command == soundImport {
		window := v.view.Send(sel("window"))
		path := field.sound.path
		chooseSoundFile(window, func(chosen string, ok bool) {
			if !ok {
				return
			}
			emitSettingsChange(field.control, path+".import", chosen)
		})
		return true
	}
	emitSettingsChange(field.control, field.sound.path+"."+command, nil)
	return true
}

func settingsPreviewSoundPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	field := v.fieldFor(sender)
	if field != nil && field.sound != nil && field.sound.get(v.lastValues).Enabled {
		emitSettingsChange(sender, field.sound.path+".preview", nil)
	}
}
