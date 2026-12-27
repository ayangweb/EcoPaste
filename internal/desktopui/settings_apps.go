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
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	sourceAppSelectWidth core.Points = 160
	// The rule panel lives inside the settings window, beside its trigger, for
	// the same reason it is an overlay and not NSGo's popover, so its metrics
	// are its own rather than the popover's defaults.
	sourceAppRulesWidth  core.Points = 286
	sourceAppRulesGap    core.Points = 4
	sourceAppRulesHeight core.Points = 220
)

// Mirrors ui's private quick transition so the Select field's state fill
// animates at the same pace as a native ui.Select.
var sourceAppSelectStateMotion = core.Transition{
	Duration:   120 * time.Millisecond,
	Easing:     core.EaseOut,
	Properties: core.TransitionBackground,
}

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
	selectGroup := sourceAppSelectGroupPrefix + fmt.Sprint(index)
	// The trigger is the native Select field's look over a pressable view: the
	// Select stays disabled so the view owns hover, press and the open panel.
	return ui.FormRow{
		TestID:  "settings-app-row-" + fmt.Sprint(index),
		Leading: sourceAppIcon(cx, app, dark),
		Title:   app.Name,
		Control: core.View{
			Ref:           state.appRuleTrigger(app.ID),
			TestID:        fmt.Sprintf("settings-app-rules-%d", index),
			Role:          core.RoleButton,
			ShowsExpanded: true,
			Expanded:      func() bool { return state.appRulesOpen.Get() == app.ID },
			LabelFunc:     label,
			Style:         core.Style{Width: core.Pt(sourceAppSelectWidth), Group: selectGroup},
			StyleFunc:     func() core.Style { return core.Style{FocusVisible: ui.FocusRing(cx, 2)} },
			OnPress: func(core.PressEvent) {
				if state.appRulesOpen.Get() == app.ID {
					state.appRulesOpen.Set("")
					return
				}
				state.appRulesOpen.Set(app.ID)
			},
			Children: []core.Node{
				core.View{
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
								return core.Style{
									GroupStyle: &core.GroupStyle{
										Name:   selectGroup,
										Hover:  &core.Style{Background: colors.Hover()},
										Active: &core.Style{Background: colors.Pressed()},
									},
								}
							},
						},
					},
				},
			},
		},
	}
}

// sourceAppRuleNodes builds the open app's rule list: the checkboxes, the
// divider before the paste rule, and the help line that follows the state.
func sourceAppRuleNodes(
	cx *core.Scope,
	state *settingsState,
	index int,
	app presentation.SettingsApp,
	output ui.Colors,
	disabled func() bool,
) []core.Node {
	mode := state.appModeSignal(app.ID, app.Mode).Get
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
	return rules
}

// sourceAppRulesOverlay shows the open app's rules inside the settings window,
// beside its trigger.
//
// It is an overlay of the window itself rather than NSGo's popover: on
// desktops NSGo presents a popover in a layered popup window of its own,
// whose DirectComposition swap chain loses the graphics device on some
// display drivers and stalls every window the process draws.
//
// The overlay stays mounted the whole time: closing it or switching apps only
// hides it and swaps its content in place. NSGo may paint in the middle of a
// view-tree update (accessibility clients pump messages synchronously), and a
// large view deleted in that update is still drawn for one frame, which leaves
// a ghost of the panel behind once the frame's damage is spent. A persistent
// view has nothing deleted to ghost.
func sourceAppRulesOverlay(
	cx *core.Scope,
	state *settingsState,
	output ui.Colors,
	disabled func() bool,
) core.Node {
	label := func() string {
		i18n.Watch(cx)
		appID := state.appRulesOpen.Get()
		_, app, ok := settingsAppByID(state.values.Get().Apps, appID)
		if !ok {
			return ""
		}
		mode := state.appModeSignal(app.ID, app.Mode).Get
		_, text := settingsAppModeText(mode())
		return i18n.Tf(i18n.SettingsAppModeA11y, app.Name) + ": " + text
	}
	body := func(cx *core.Scope) core.Node {
		appID := state.appRulesOpen.Get()
		index, app, ok := settingsAppByID(state.values.Get().Apps, appID)
		if !ok {
			index, app = 0, presentation.SettingsApp{}
		}
		return core.View{
			Style:    core.Style{Gap: 2},
			Children: sourceAppRuleNodes(cx, state, index, app, output, disabled),
		}
	}
	style := func() core.Style {
		appID := state.appRulesOpen.Get()
		window := state.windowSize.Get()
		if appID == "" || window.Width <= 0 || window.Height <= 0 {
			return core.Style{Display: core.DisplayNone}
		}
		anchor, placed := state.appRuleTrigger(appID).Bounds()
		if !placed {
			return core.Style{Display: core.DisplayNone}
		}
		gap := sourceAppRulesGap
		below := window.Height - (anchor.Origin.Y + anchor.Size.Height) - gap
		above := anchor.Origin.Y - gap
		flyout := ui.FinOf(cx).Menu().Over(core.Style{
			CornerRadius: ui.RadiusCard, BorderWidth: 1, Color: ui.ColorsOf(cx).Text(),
		})
		flyout.Width = core.Pt(sourceAppRulesWidth)
		flyout.Padding = core.All(12)
		flyout.Gap = 2
		flyout.Right = core.Pt(window.Width - (anchor.Origin.X + anchor.Size.Width))
		// Below the trigger where the panel fits whole, as the popover went,
		// otherwise above it: the panel never hangs out of the window.
		if below >= sourceAppRulesHeight || below >= above {
			flyout.Top = core.Pt(anchor.Origin.Y + anchor.Size.Height + gap)
		} else {
			flyout.Bottom = core.Pt(window.Height - anchor.Origin.Y + gap)
		}
		return flyout
	}
	return core.Overlay{
		StyleFunc: style,
		Role:      core.RoleDialog,
		LabelFunc: label,
		OnPressOutside: func(at core.Point) {
			appID := state.appRulesOpen.Get()
			if appID == "" {
				return
			}
			// A press on the trigger is the trigger's own toggle.
			if trigger, ok := state.appRuleTrigger(appID).Bounds(); ok && trigger.Contains(at) {
				return
			}
			state.appRulesOpen.Set("")
		},
		OnCancel: func() { state.appRulesOpen.Set("") },
		Children: []core.Node{core.Dynamic(body)},
	}
}

func settingsAppByID(apps []presentation.SettingsApp, id string) (int, presentation.SettingsApp, bool) {
	for i, app := range apps {
		if app.ID == id {
			return i, app, true
		}
	}
	return 0, presentation.SettingsApp{}, false
}

func sourceAppIcon(cx *core.Scope, app presentation.SettingsApp, dark bool) core.Node {
	placeholder := trimmedTile(kubai.AppWindow, blueTint, dark, 24)
	if app.IconPath != "" {
		return bareImage(cx, core.ImageSource{URI: fileURI(app.IconPath)}, 24, placeholder, "settings-source-icon-"+app.ID)
	}
	return placeholder
}
