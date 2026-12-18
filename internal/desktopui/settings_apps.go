package desktopui

import (
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

var settingsAppRules = [...]struct {
	mode sourceapp.Mode
	name i18n.Key
	help i18n.Key
}{
	{sourceapp.ModeBlockCapture, i18n.SettingsAppModeBlockCapture, i18n.SettingsAppRuleBlockCaptureHelp},
	{sourceapp.ModeCopyPlain, i18n.SettingsAppModeCopyPlain, i18n.SettingsAppRuleCopyPlainHelp},
	{sourceapp.ModeSkipSensitive, i18n.SettingsAppModeSkipSensitive, i18n.SettingsAppRuleSkipSensitiveHelp},
	{sourceapp.ModePastePlain, i18n.SettingsAppModePastePlain, i18n.SettingsAppRulePastePlainHelp},
	{sourceapp.ModeBlockWake, i18n.SettingsAppModeBlockWake, i18n.SettingsAppRuleBlockWakeHelp},
}

func settingsAppModeText(mode sourceapp.Mode) (summary, detail string) {
	var labels []string
	for _, rule := range settingsAppRules {
		if mode.Has(rule.mode) {
			labels = append(labels, i18n.T(rule.name))
		}
	}
	switch len(labels) {
	case 0:
		summary = i18n.T(i18n.SettingsAppModeAllowed)
		return summary, summary
	case 1:
		return labels[0], labels[0]
	default:
		return i18n.Tf(i18n.SettingsAppRuleCount, len(labels)), strings.Join(labels, " · ")
	}
}

func sourceAppsSection(
	cx *core.Scope,
	state *settingsState,
	values presentation.SettingsValues,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) core.Node {
	rows := make([]core.Node, 0, len(values.Apps))
	for i, app := range values.Apps {
		rows = append(rows, sourceAppRow(cx, state, i, app, output, dark, disabled))
	}
	return settingsSection(cx, output, i18n.T(i18n.SettingsAppsSection), &settingsHelp{
		key: i18n.SettingsAppsIntroWindows,
		id:  "settings-info-apps",
	}, rows...)
}

func sourceAppRow(
	cx *core.Scope,
	state *settingsState,
	index int,
	app presentation.SettingsApp,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) core.Node {
	mode := func() sourceapp.Mode {
		for _, current := range state.values.Get().Apps {
			if current.ID == app.ID {
				return current.Mode
			}
		}
		return app.Mode
	}
	summary := func() string {
		i18n.Watch(cx)
		text, _ := settingsAppModeText(mode())
		return text
	}
	label := func() string {
		i18n.Watch(cx)
		_, text := settingsAppModeText(mode())
		return i18n.Tf(i18n.SettingsAppModeA11y, app.Name) + ": " + text
	}
	rules := make([]core.Node, 0, len(settingsAppRules)+2)
	for _, rule := range settingsAppRules {
		rule := rule
		if rule.mode == sourceapp.ModePastePlain {
			rules = append(rules, core.View{
				Style: core.Style{
					Height: core.Pt(1), Background: output.Border(),
					Margin: core.Edges{Top: 4, Bottom: 4},
				},
			})
		}
		rules = append(rules, ui.Checkbox{
			TestID:   fmt.Sprintf("settings-app-rule-%d-%s", index, rule.mode.String()),
			Checked:  func() bool { return mode().Has(rule.mode) },
			Disabled: func() bool { return disabled() || mode().DisabledRules().Has(rule.mode) },
			TextFunc: func() string {
				i18n.Watch(cx)
				return i18n.T(rule.name)
			},
			OnChange: func(checked bool) {
				current := mode()
				next := current.WithRule(rule.mode, checked)
				if next == current {
					return
				}
				state.apply(presentation.SourceAppModePath, presentation.SettingsAppSelection{
					ID: app.ID, Name: app.Name, Mode: next,
				})
			},
		})
	}
	rules = append(rules, core.Text{
		ContentFunc: func() string {
			i18n.Watch(cx)
			current := mode()
			if current.DisabledRules() != 0 {
				return i18n.T(i18n.SettingsAppRuleCaptureConflict)
			}
			if state.values.Get().SecretHandling == string(settings.SecretHandlingSkip) {
				return i18n.T(i18n.SettingsAppRuleGlobalSkip)
			}
			return i18n.T(i18n.SettingsAppRulePopoverHelp)
		},
		Style:    core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
		MaxLines: 3,
	})
	return ui.FormRow{
		TestID:  "settings-app-row-" + fmt.Sprint(index),
		Leading: sourceAppIcon(app, dark),
		Title:   app.Name,
		Control: ui.Popover{
			Open: func() bool { return state.appRulesOpen.Get() == app.ID },
			OnOpenChange: func(open bool, _ base.Reason) {
				if open {
					state.appRulesOpen.Set(app.ID)
					return
				}
				if state.appRulesOpen.Get() == app.ID {
					state.appRulesOpen.Set("")
				}
			},
			Trigger: ui.Button{
				TextFunc: summary,
				LabelFunc: func() string {
					return i18n.Tf(i18n.SettingsAppModeA11y, app.Name)
				},
				Variant: ui.ButtonSecondary,
				Size:    ui.SizeSmall,
				Style:   core.Style{MinWidth: core.Pt(80), FontSize: 12, CornerRadius: ui.RadiusFull},
			},
			Placement: core.PlaceBottom,
			Align:     core.AlignEnd,
			LabelFunc: label,
			TestID:    fmt.Sprintf("settings-app-rules-%d", index),
			Style:     core.Style{Width: core.Pt(286), Padding: core.All(12), Gap: 2},
			Children:  rules,
		},
	}
}

func sourceAppIcon(app presentation.SettingsApp, dark bool) core.Node {
	if app.IconPath != "" {
		return ui.Image{
			Source:      core.ImageSource{URI: fileURI(app.IconPath)},
			AspectRatio: 1,
			Style: core.Style{
				Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 6,
				BorderCurve: core.BorderCurveContinuous, FlexShrink: core.NoShrink,
			},
			Placeholder: trimmedTile(kubai.AppWindow, blueTint, dark, 24),
		}
	}
	return trimmedTile(kubai.AppWindow, blueTint, dark, 24)
}
