package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	aboutIconSize    core.Points = 110
	aboutCardRadius  core.Points = 16
	aboutInfoRowSize core.Points = 50
	aboutRowIconSize core.Points = 16
	aboutRowInset    core.Points = 16
)

var (
	aboutVersionTint     = core.RGB(0x30D158)
	aboutSourceTint      = core.RGB(0x5393FF)
	aboutFeedbackTint    = core.RGB(0xFF9F0A)
	aboutDiagnosticsTint = core.RGB(0xBF5AF2)
	aboutLogsTint        = core.RGB(0xA2845E)
)

func aboutSettings(state *settingsState, model Model, output ui.Colors, dark bool, disabled func() bool) core.Node {
	hero := core.View{
		Style: core.Style{Direction: core.Column, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			aboutHeroIcon(model, dark),
			ui.Text("EcoPaste", 24, ui.Semibold, output.Text),
		},
	}
	card := core.View{
		TestID: "settings-about-card",
		Style: core.Style{
			Width:        core.Pct(100),
			Direction:    core.Column,
			CornerRadius: aboutCardRadius,
			BorderCurve:  core.BorderCurveContinuous,
			Overflow:     core.Hidden,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: ui.Alpha(output.Text(), 0.045)}
		},
		Children: aboutInfoRows(state, model, output, disabled),
	}
	notice := core.Dynamic(func(*core.Scope) core.Node {
		text := state.aboutNotice.Get()
		if text == "" {
			return core.View{}
		}
		return core.View{
			TestID: "settings-about-notice",
			Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6},
			Children: []core.Node{
				kubai.Icon{Symbol: kubai.CircleCheck(), Size: 14, Color: output.Up()},
				ui.Text(text, 12, ui.Regular, output.Muted),
			},
		}
	})
	return core.View{
		TestID: "settings-about",
		Style:  core.Style{Width: core.Pct(100), Direction: core.Column, Gap: 24},
		Children: []core.Node{
			hero,
			core.View{
				Style:    core.Style{Direction: core.Column, Gap: 10},
				Children: []core.Node{card, notice},
			},
		},
	}
}

func aboutHeroIcon(model Model, dark bool) core.Node {
	if len(model.AppIcon) > 0 {
		// Render the app icon without ui.Image's inset well: the icon asset
		// carries its own transparent margin and shadow, and macOS shows the
		// raw applicationIconImage with no backdrop behind it.
		return core.Image{
			Source:     core.ImageSource{Data: model.AppIcon},
			ResizeMode: core.Contain,
			Label:      "EcoPaste",
			TestID:     "settings-about-icon",
			Style:      core.Style{Width: core.Pt(aboutIconSize), Height: core.Pt(aboutIconSize)},
		}
	}
	tint := blueTint(dark)
	return core.View{
		TestID: "settings-about-icon",
		Style: core.Style{
			Width: core.Pt(aboutIconSize), Height: core.Pt(aboutIconSize), CornerRadius: 26,
			BorderCurve: core.BorderCurveContinuous, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: tintFill(tint, dark)}
		},
		Children: []core.Node{kubai.Icon{Symbol: kubai.AppWindow(), Size: 44, Color: tint}},
	}
}

func aboutInfoRows(state *settingsState, model Model, output ui.Colors, disabled func() bool) []core.Node {
	version := model.Version
	if version == "" {
		version = i18n.T(i18n.SettingsDevBuild)
	}
	updateButton := aboutActionButton(ui.Button{
		Text:      i18n.T(i18n.SettingsUpdateCheck),
		Label:     i18n.T(i18n.SettingsUpdateCheck),
		TextStyle: core.Style{Color: output.Accent()},
		Disabled:  disabled,
		TestID:    "settings-about-update",
		OnPress: func() {
			state.runAboutAction("update.check", func() error { return state.model.CheckForUpdates() }, "")
		},
	})
	versionRow := aboutRow(output, kubai.Tag(), aboutVersionTint, i18n.T(i18n.SettingsAboutVersion),
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
			Children: []core.Node{
				core.View{
					TestID:   "settings-about-version",
					Children: []core.Node{ui.Text(version, 13, ui.Regular, output.Muted)},
				},
				aboutTooltip(i18n.T(i18n.SettingsUpdateIntro), updateButton),
			},
		})
	sourceRow := aboutRow(output, kubai.Link(), aboutSourceTint, i18n.T(i18n.SettingsAboutSource), aboutRowAction(state, output, disabled,
		"GitHub ↗", i18n.T(i18n.SettingsAboutSourceA11y), i18n.T(i18n.SettingsAboutSourceA11y), "settings-about-source",
		func() error { return state.model.OpenSource() }))
	feedbackRow := aboutRow(output, kubai.MessageSquare(), aboutFeedbackTint, i18n.T(i18n.SettingsAboutFeedback), aboutRowAction(state, output, disabled,
		"GitHub Issues ↗", i18n.T(i18n.SettingsAboutFeedbackA11y), i18n.T(i18n.SettingsAboutFeedbackA11y), "settings-about-feedback",
		func() error { return state.model.OpenIssues() }))
	diagnosticsRow := aboutRow(output, kubai.HeartPulse(), aboutDiagnosticsTint, i18n.T(i18n.SettingsAboutDiagnostics), aboutRowAction(state, output, disabled,
		i18n.T(i18n.MenuCopy), i18n.T(i18n.SettingsAboutDiagnostics), i18n.T(i18n.SettingsAboutDiagnosticsHelpWindows), "settings-about-diagnostics",
		func() error { return state.model.CopyDiagnostics() }))
	logsRow := aboutRow(output, kubai.FolderOpen(), aboutLogsTint, i18n.T(i18n.SettingsAboutLogs), aboutRowAction(state, output, disabled,
		i18n.T(i18n.SettingsOpen), i18n.T(i18n.SettingsAboutLogs), i18n.T(i18n.SettingsAboutLogsHelpWindows), "settings-about-logs",
		func() error { return state.model.OpenLogs() }))
	rows := []core.Node{versionRow, sourceRow, feedbackRow, diagnosticsRow, logsRow}
	children := make([]core.Node, 0, len(rows)*2-1)
	for i, row := range rows {
		if i > 0 {
			children = append(children, aboutSeparator(output))
		}
		children = append(children, row)
	}
	return children
}

func aboutRow(output ui.Colors, symbol *kubai.Symbol, tint core.Color, title string, trailing core.Node) core.Node {
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Height:     core.Pt(aboutInfoRowSize),
			Padding:    core.Edges{Left: aboutRowInset, Right: 8},
			Gap:        6,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width: core.Pt(aboutRowIconSize), Height: core.Pt(aboutRowIconSize),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
				},
				Children: []core.Node{kubai.Icon{Symbol: symbol, Size: aboutRowIconSize, Color: tint}},
			},
			core.View{
				Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
				Children: []core.Node{ui.Text(title, 13, ui.Regular, output.Text)},
			},
			trailing,
		},
	}
}

func aboutSeparator(output ui.Colors) core.Node {
	return core.View{
		Style: core.Style{Height: core.Pt(1), Margin: core.Edges{Left: aboutRowInset, Right: aboutRowInset}},
		StyleFunc: func() core.Style {
			return core.Style{Background: output.Line()}
		},
	}
}

func aboutRowAction(state *settingsState, output ui.Colors, disabled func() bool, text, label, help, testID string, action func() error) core.Node {
	button := aboutActionButton(ui.Button{
		Text:      text,
		Label:     label,
		TextStyle: core.Style{Color: output.Accent()},
		Disabled:  disabled,
		TestID:    testID,
		OnPress: func() {
			success := ""
			if testID == "settings-about-diagnostics" {
				success = i18n.T(i18n.SettingsCopied)
			}
			state.runAboutAction(testID, action, success)
		},
	})
	return aboutTooltip(help, button)
}

func aboutActionButton(button ui.Button) ui.Button {
	button.Variant = ui.ButtonGhost
	button.Size = ui.SizeSmall
	button.Style = core.Style{Padding: core.Symmetric(5, 8)}
	return button
}

func aboutTooltip(help string, trigger core.Node) core.Node {
	if help == "" {
		return trigger
	}
	return ui.Tooltip{Text: help, Placement: core.PlaceBottom, Trigger: trigger}
}
