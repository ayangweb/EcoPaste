package desktopui

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	settingsInfoButtonSize core.Points = 18
	settingsInfoIconSize   core.Points = 14
	settingsInfoOpenDelay              = 120 * time.Millisecond
	settingsInfoCloseDelay             = 150 * time.Millisecond
	settingsInfoMaxWidth   core.Points = 260
	settingsInfoPadding    core.Points = 12
)

// settingsHelp describes the macOS-style "?" hint a settings title carries:
// the hint copy, an optional selectable detail line, and a test ID.
type settingsHelp struct {
	key    i18n.Key
	detail func() string
	id     string
}

// settingsInfoButton mirrors the macOS settings info button: resting on it or
// focusing it reveals the hint in a HoverCard instead of leaving explanatory
// text under every section.
func settingsInfoButton(cx *core.Scope, colors ui.Colors, help settingsHelp) core.Node {
	buttonStyle := ui.Themed(cx, func() core.Style {
		style := iconButtonStateStyle(colors.Text())
		style.FocusVisible = ui.FocusRing(cx, 1)
		return style
	})
	trigger := base.Button{
		Label:  i18n.T(i18n.SettingsInfoA11y),
		TestID: help.id,
		Style: core.Style{
			Width:          core.Pt(settingsInfoButtonSize),
			Height:         core.Pt(settingsInfoButtonSize),
			CornerRadius:   settingsInfoButtonSize / 2,
			BorderCurve:    core.BorderCurveContinuous,
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
		},
		StyleFunc: buttonStyle,
		Children:  []core.Node{ui.Icon(iconHelp, settingsInfoIconSize, colors.Muted)},
	}
	hintStyle := core.Style{
		FontSize:   12,
		LineHeight: 17,
		MaxWidth:   core.Pt(settingsInfoMaxWidth - 2*settingsInfoPadding),
	}
	children := []core.Node{
		core.Text{
			Content: i18n.T(help.key),
			Style:   hintStyle,
			StyleFunc: func() core.Style {
				return core.Style{Color: colors.Text()}
			},
		},
	}
	if help.detail != nil {
		children = append(children, core.Text{
			ContentFunc: help.detail,
			Selectable:  core.SelectableOn,
			Style:       hintStyle,
			StyleFunc: func() core.Style {
				return core.Style{Color: colors.Muted()}
			},
		})
	}
	return ui.HoverCard{
		OpenDelay:  settingsInfoOpenDelay,
		CloseDelay: settingsInfoCloseDelay,
		Placement:  core.PlaceBottom,
		Align:      core.AlignStart,
		Trigger:    trigger,
		Style: core.Style{
			Padding:  core.All(settingsInfoPadding),
			Gap:      6,
			MinWidth: core.Pt(120),
			MaxWidth: core.Pt(settingsInfoMaxWidth),
		},
		Children: children,
	}
}

// settingsSection renders a ui.FormSection whose title carries a "?" hint
// button. The header keeps FormSection's title metrics and the card stays the
// official FormSection component.
func settingsSection(cx *core.Scope, colors ui.Colors, title string, help *settingsHelp, rows ...core.Node) core.Node {
	if help == nil {
		return ui.FormSection{Title: title, Children: rows}
	}
	header := core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        2,
			Padding:    core.Symmetric(0, 12),
		},
		Children: []core.Node{
			core.Text{
				Content: title,
				Role:    core.RoleHeader,
				Style:   core.Style{FontSize: 12, FontWeight: ui.Medium},
				StyleFunc: func() core.Style {
					return core.Style{Color: colors.Muted()}
				},
			},
			settingsInfoButton(cx, colors, *help),
		},
	}
	return core.View{
		Style:    core.Style{Gap: 6},
		Children: []core.Node{header, ui.FormSection{Children: rows}},
	}
}

// settingsInfoRow mirrors ui.FormRow for rows whose title carries a "?" hint;
// ui.FormRow titles are plain strings with no room for a sibling control.
func settingsInfoRow(cx *core.Scope, colors ui.Colors, title string, help settingsHelp, control core.Node) core.Node {
	titleRow := core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        2,
			FlexGrow:   1,
			FlexShrink: core.Shrink(1),
			MinWidth:   core.Pt(0),
		},
		Children: []core.Node{
			core.Text{
				Content:   title,
				Style:     core.Style{FlexShrink: core.Shrink(1)},
				StyleFunc: func() core.Style { return ui.TypeBody.Merge(core.Style{Color: colors.Text()}) },
			},
			settingsInfoButton(cx, colors, help),
		},
	}
	children := []core.Node{titleRow}
	if control != nil {
		children = append(children, core.View{
			Style:    core.Style{FlexShrink: core.NoShrink},
			Children: []core.Node{control},
		})
	}
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        10,
			MinHeight:  core.Pt(40),
			Padding:    core.Symmetric(6, 12),
		},
		Children: children,
	}
}

// settingsActionButton is the official NSGo outline/danger button shaped like
// the macOS capsule settings button: 24 pt tall, 13 pt text, 68 pt minimum.
func settingsActionButton(text func() string, testID string, danger bool, disabled func() bool, onPress func()) ui.Button {
	variant := ui.ButtonOutline
	if danger {
		variant = ui.ButtonDanger
	}
	return ui.Button{
		TextFunc:  text,
		Variant:   variant,
		Size:      ui.SizeSmall,
		TextStyle: core.Style{FontSize: 13},
		Style:     core.Style{MinWidth: core.Pt(68), CornerRadius: ui.RadiusFull},
		Disabled:  disabled,
		TestID:    testID,
		OnPress:   onPress,
	}
}
