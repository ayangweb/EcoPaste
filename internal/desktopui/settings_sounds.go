package desktopui

import (
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	soundMenuWidth  core.Points = 132
	soundMenuHeight core.Points = 24
)

func applySoundSettingValue(v presentation.SettingsValues, event, command string, value any) presentation.SettingsValues {
	target := &v.CopySound
	if event == "paste" {
		target = &v.PasteSound
	}
	switch command {
	case "enabled":
		if on, ok := value.(bool); ok {
			target.Enabled = on
		}
	case "effect":
		if effect, ok := value.(string); ok {
			target.Effect = effect
		}
	case "import":
		if path, ok := value.(string); ok && path != "" {
			target.Effect = string(settings.SoundCustom)
			target.CustomName = filepath.Base(path)
		}
	case "remove":
		target.CustomName = ""
		if target.Effect == string(settings.SoundCustom) {
			if event == "paste" {
				target.Effect = string(settings.SoundDrop)
			} else {
				target.Effect = string(settings.SoundTap)
			}
		}
	}
	return v
}

func soundRow(cx *core.Scope, state *settingsState, event string, icon func() *kubai.Symbol, tint func(bool) core.Color, dark bool, current presentation.SoundSettings, disabled func() bool, apply applyFunc) ui.FormRow {
	path := "sounds." + event
	title := i18n.SettingsCopySound
	previewTitle := i18n.SettingsPreviewCopySound
	if event == "paste" {
		title = i18n.SettingsPasteSound
		previewTitle = i18n.SettingsPreviewPasteSound
	}
	children := make([]core.Node, 0, 3)
	if current.Enabled {
		children = append(children,
			soundEffectMenu(cx, state, path, current, disabled, apply),
			soundPreviewButton(cx, path, previewTitle, disabled, apply),
		)
	}
	children = append(children, ui.Switch{
		Checked:  func() bool { return current.Enabled },
		Disabled: disabled,
		OnChange: func(on bool) { apply(path+".enabled", on) },
		TestID:   "settings-" + strings.ReplaceAll(path+".enabled", ".", "-"),
	})
	return ui.FormRow{
		Leading:      settingsLeading(icon, tint, dark),
		LeadingWidth: 24,
		Title:        i18n.T(title),
		Control: core.View{
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
			Children: children,
		},
	}
}

func soundEffectLabel(effect string) string {
	switch effect {
	case string(settings.SoundDrop):
		return i18n.T(i18n.SettingsSoundDrop)
	case string(settings.SoundChime):
		return i18n.T(i18n.SettingsSoundChime)
	default:
		return i18n.T(i18n.SettingsSoundTap)
	}
}

func soundSelectionLabel(current presentation.SoundSettings) string {
	if current.Effect == string(settings.SoundCustom) && current.CustomName != "" {
		return current.CustomName
	}
	return soundEffectLabel(current.Effect)
}

func soundEffectMenu(cx *core.Scope, state *settingsState, path string, current presentation.SoundSettings, disabled func() bool, apply applyFunc) core.Node {
	colors := ui.ColorsOf(cx)
	label := func() string { return soundSelectionLabel(current) }
	face := soundMenuFace(colors, label, disabled)
	prefix := "settings-" + strings.ReplaceAll(path, ".", "-")
	if disabled != nil && disabled() {
		return face
	}
	effect := current.Effect
	customName := current.CustomName
	preset := func(value string, title i18n.Key) ui.MenuItem {
		return ui.MenuItem{
			TextFunc: func() string { return i18n.T(title) },
			Checked:  func() bool { return effect == value },
			OnSelect: func() { apply(path+".effect", value) },
			TestID:   prefix + "-" + value,
		}
	}
	items := []core.Node{
		preset(string(settings.SoundTap), i18n.SettingsSoundTap),
		preset(string(settings.SoundDrop), i18n.SettingsSoundDrop),
		preset(string(settings.SoundChime), i18n.SettingsSoundChime),
	}
	if customName != "" {
		items = append(items, ui.MenuItem{
			Text:     customName,
			Checked:  func() bool { return effect == string(settings.SoundCustom) },
			OnSelect: func() { apply(path+".effect", string(settings.SoundCustom)) },
			TestID:   prefix + "-custom",
		})
	}
	items = append(items, ui.MenuSeparator{})
	if customName == "" {
		items = append(items, ui.MenuItem{
			TextFunc: func() string { return i18n.T(i18n.SettingsSoundImport) },
			OnSelect: func() { pickSoundFile(cx, state, path) },
			TestID:   prefix + "-import",
		})
	} else {
		items = append(items,
			ui.MenuItem{
				TextFunc: func() string { return i18n.T(i18n.SettingsSoundReplace) },
				OnSelect: func() { pickSoundFile(cx, state, path) },
				TestID:   prefix + "-import",
			},
			ui.MenuItem{
				TextFunc: func() string { return i18n.T(i18n.SettingsSoundRemove) },
				OnSelect: func() { apply(path+".remove", nil) },
				TestID:   prefix + "-remove",
			},
		)
	}
	menu := ui.Menu{
		Face:      face,
		Placement: core.PlaceBottom,
		Align:     core.AlignEnd,
		LabelFunc: label,
		TestID:    prefix + "-effect",
		Children:  items,
	}
	if current.Effect == string(settings.SoundCustom) && customName != "" {
		return ui.Tooltip{
			TextFunc:  func() string { return customName },
			Placement: core.PlaceBottom,
			Trigger:   menu,
		}
	}
	return menu
}

func soundMenuFace(colors ui.Colors, label func() string, disabled func() bool) core.Node {
	rest := colors.Raised()
	hover := colors.Hover()
	pressed := colors.Pressed()
	return core.View{
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Width:        core.Pt(soundMenuWidth),
			Height:       core.Pt(soundMenuHeight),
			Padding:      core.Symmetric(0, 8),
			Gap:          4,
			CornerRadius: 8,
			BorderCurve:  core.BorderCurveContinuous,
			BorderWidth:  1,
			BorderColor:  colors.Border(),
			FlexShrink:   core.NoShrink,
		},
		StyleFunc: func() core.Style {
			if disabled != nil && disabled() {
				return core.Style{Background: rest, Opacity: core.Alpha(0.4)}
			}
			return core.Style{
				Background: rest,
				Hover:      &core.Style{Background: hover},
				Pressed:    &core.Style{Background: pressed},
				Expanded:   &core.Style{Background: hover},
			}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: label,
				MaxLines:    1,
				Style: core.Style{
					Color:      colors.Text(),
					FontSize:   12,
					FontWeight: ui.Medium,
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
				},
			},
			ui.IconOf(iconChevronDown, 14, func() core.Color { return colors.Muted() }),
		},
	}
}

func soundPreviewButton(cx *core.Scope, path string, previewTitle i18n.Key, disabled func() bool, apply applyFunc) core.Node {
	button := ui.Button{
		TextFunc:  func() string { return i18n.T(i18n.SettingsSoundPreview) },
		LabelFunc: func() string { return i18n.T(previewTitle) },
		Variant:   ui.ButtonSecondary,
		Size:      ui.SizeSmall,
		Disabled:  disabled,
		TestID:    "settings-" + strings.ReplaceAll(path+".preview", ".", "-"),
		OnPress:   func() { apply(path+".preview", nil) },
	}
	return ui.Tooltip{
		TextFunc:  func() string { return i18n.T(previewTitle) },
		Placement: core.PlaceBottom,
		Trigger:   button,
	}
}

func pickSoundFile(cx *core.Scope, state *settingsState, path string) {
	extensions := presentation.SoundFileExtensions()
	types := make([]string, len(extensions))
	for i, extension := range extensions {
		types[i] = "." + extension
	}
	cx.PickFiles(core.PickFilesOptions{
		Limit:     1,
		Types:     types,
		TypesName: "Audio",
		Title:     i18n.T(i18n.SettingsSoundChoose),
	}, func(files []core.File, err error) {
		if err != nil || len(files) == 0 || files[0].Path == "" {
			return
		}
		state.apply(path+".import", files[0].Path)
	})
}
