package desktopui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const sourceAppSelectWidth core.Points = 160

// The rule popover keeps ui.Popover's surface and motion while its trigger is
// the native Select field rather than ui.Popover's Button.
var (
	sourceAppPopoverMotion = core.Transition{
		Duration:   140 * time.Millisecond,
		Easing:     core.EaseOut,
		Properties: core.TransitionOpacity | core.TransitionTransform,
	}
	sourceAppPopoverStarting = core.Style{Opacity: core.Alpha(0), Transform: core.Transform{Scale: 0.96}}
	sourceAppPopoverEnding   = core.Style{Opacity: core.Alpha(0)}
	// Mirrors ui's private quick transition so the Select field's state fill
	// and edge animate at the same pace as a native ui.Select.
	sourceAppSelectStateMotion = core.Transition{
		Duration:   120 * time.Millisecond,
		Easing:     core.EaseOut,
		Properties: core.TransitionBackground | core.TransitionBorder,
	}
)

const sourceAppSelectGroupPrefix = "source-app-select-state-"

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
	mode := state.appModeSignal(app.ID, app.Mode).Get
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
	selectGroup := sourceAppSelectGroupPrefix + fmt.Sprint(index)
	return ui.FormRow{
		TestID:  "settings-app-row-" + fmt.Sprint(index),
		Leading: sourceAppIcon(cx, app, dark),
		Title:   app.Name,
		Control: base.Popover{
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
			Trigger: core.View{
				Style:                       core.Style{Width: core.Pt(sourceAppSelectWidth)},
				PointerEvents:               core.PointerEventsNone,
				AccessibilityElementsHidden: func() bool { return true },
				Children: []core.Node{
					ui.Select[string]{
						Options: []ui.Option[string]{{
							Value:     app.ID,
							LabelFunc: summary,
						}},
						Value:     func() string { return app.ID },
						LabelFunc: label,
						Disabled:  func() bool { return true },
						TestID:    fmt.Sprintf("settings-app-select-%d", index),
						Style:     core.Style{Width: core.Pt(sourceAppSelectWidth)},
					},
					// The inner Select cannot take hover because the popover
					// wrapper owns the pointer, so this state layer paints
					// the native Select colors over its resting field.
					core.View{
						TestID:        fmt.Sprintf("settings-app-select-state-%d", index),
						PointerEvents: core.PointerEventsNone,
						Style: core.Style{
							Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
							CornerRadius: ui.RadiusControl, BorderCurve: core.BorderCurveContinuous,
							Transition: sourceAppSelectStateMotion,
						},
						StyleFunc: func() core.Style {
							colors := ui.ColorsOf(cx)
							stateStyle := core.Style{
								GroupStyle: &core.GroupStyle{
									Name:   selectGroup,
									Hover:  &core.Style{Background: colors.Hover()},
									Active: &core.Style{Background: colors.Pressed()},
								},
							}
							if state.appRulesOpen.Get() == app.ID {
								stateStyle.BorderWidth = 1
								stateStyle.BorderColor = colors.Accent()
							}
							return stateStyle
						},
					},
				},
			},
			Placement: core.PlaceBottom,
			Align:     core.AlignEnd,
			Offset:    4,
			Margin:    8,
			LabelFunc: label,
			TestID:    fmt.Sprintf("settings-app-rules-%d", index),
			Style:     core.Style{Width: core.Pt(sourceAppSelectWidth), Group: selectGroup},
			StyleFunc: func() core.Style { return core.Style{FocusVisible: ui.FocusRing(cx, 2)} },
			PopupStyle: core.Style{
				Padding: core.All(12), Gap: 8, MinWidth: core.Pt(200), MaxWidth: core.Pt(360),
				Transition: sourceAppPopoverMotion,
			},
			PopupStyleFunc: func() core.Style {
				return ui.FinOf(cx).Menu().Over(core.Style{
					CornerRadius: ui.RadiusCard, BorderWidth: 1, Color: ui.ColorsOf(cx).Text(),
				}).Merge(core.Style{Width: core.Pt(286), Padding: core.All(12), Gap: 2})
			},
			StartingStyle: sourceAppPopoverStarting,
			EndingStyle:   sourceAppPopoverEnding,
			Children:      rules,
		},
	}
}

func sourceAppIcon(cx *core.Scope, app presentation.SettingsApp, dark bool) core.Node {
	placeholder := trimmedTile(kubai.AppWindow, blueTint, dark, 24)
	if app.IconPath != "" {
		return bareImage(cx, core.ImageSource{URI: fileURI(app.IconPath)}, 24, placeholder, "settings-source-icon-"+app.ID)
	}
	return placeholder
}
