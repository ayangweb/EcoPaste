//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ebitengine/purego/objc"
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

type settingsAppRulePopover struct {
	row     int
	popover objc.ID
	checks  map[sourceapp.Mode]objc.ID
	detail  objc.ID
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

func (entry settingsAppRowView) layout(detail string) {
	frame := send[CGRect](entry.control, sel("frame"))
	nameWidth := max(1, frame.Origin.X-settingsAppTextInset-settingsAppTextGap)
	setFrame(entry.name, settingsAppTextInset, (settingsAppRowHeight-18)/2, nameWidth, 18)
	entry.control.Send(sel("setToolTip:"), nsString(detail))
	entry.control.Send(sel("setAccessibilityHelp:"), nsString(detail))
}

func (v *SettingsView) updateSourceAppRuleControls(row int) {
	entry := v.appsRowViews[row]
	mode := v.apps[row].Mode
	summary, detail := settingsAppModeText(mode)
	setSettingsAppRuleControlTitle(entry.control, summary)
	entry.layout(detail)
	if v.appRules != nil && v.appRules.row == row {
		v.appRules.update(mode, v.lastValues.SecretHandling)
	}
}

func settingsAppRulesPressed(sender objc.ID) {
	if view := settingsViews[sender]; view != nil {
		view.toggleSourceAppRulePopover(int(send[int64](sender, sel("tag"))))
	}
}

func (v *SettingsView) toggleSourceAppRulePopover(row int) {
	if v.appRules != nil && v.appRules.row == row && send[bool](v.appRules.popover, sel("isShown")) {
		v.closeSourceAppRules()
		return
	}
	if v.appRules == nil || v.appRules.row != row {
		v.closeSourceAppRules()
		v.appRules = v.newSourceAppRules(row)
	}
	v.appRules.update(v.apps[row].Mode, v.lastValues.SecretHandling)
	entry := v.appsRowViews[row]
	if entry.view.Send(sel("window")) != 0 {
		// Keep the anchor fixed while the summary changes width.
		anchor := send[CGRect](entry.control, sel("frame"))
		showPopover(v.appRules.popover, entry.view, anchor, 3)
	}
}

func (v *SettingsView) newSourceAppRules(row int) *settingsAppRulePopover {
	const (
		width      = 286.0
		rowGap     = 2.0
		groupGap   = 12.0
		helpHeight = 30.0
		helpGap    = 8.0
		height     = 2*popoverContentPadding + float64(len(settingsAppRules))*(settingsControlHeight+rowGap) - rowGap + groupGap + helpGap + helpHeight
	)
	content := newPopoverContentView(width, height)
	defer content.Send(sel("release"))
	controller := newPopoverController(content)
	defer controller.Send(sel("release"))
	editor := &settingsAppRulePopover{
		row:     row,
		popover: objc.ID(class("NSPopover")).Send(sel("new")),
		checks:  make(map[sourceapp.Mode]objc.ID, len(settingsAppRules)),
	}
	editor.popover.Send(sel("setBehavior:"), int64(1))
	editor.popover.Send(sel("setContentViewController:"), controller)
	setPopoverContentSize(editor.popover, content, width, height)

	inner := popoverContentBounds(width, height, popoverContentPadding)
	y := height - popoverContentPadding
	for _, rule := range settingsAppRules {
		if rule.mode == sourceapp.ModePastePlain {
			separator := objc.ID(classNSBox).Send(sel("new"))
			separator.Send(sel("setBoxType:"), int64(2))
			setFrame(separator, inner.Origin.X, y-groupGap/2, inner.Size.Width, 1)
			content.Send(sel("addSubview:"), separator)
			separator.Send(sel("release"))
			y -= groupGap
		}
		y -= settingsControlHeight
		check := objc.ID(class("NSButton")).Send(sel("checkboxWithTitle:target:action:"),
			nsString(i18n.T(rule.name)), settingsAppsTarget, sel("appRuleChanged:"))
		check.Send(sel("setFocusRingType:"), int64(1))
		check.Send(sel("setTag:"), int64(rule.mode))
		setFrame(check, inner.Origin.X, y, inner.Size.Width, settingsControlHeight)
		content.Send(sel("addSubview:"), check)
		settingsViews[check] = v
		editor.checks[rule.mode] = check
		y -= rowGap
	}
	editor.detail = objc.ID(classNSTextField).Send(sel("wrappingLabelWithString:"), nsString(""))
	editor.detail.Send(sel("setFont:"), systemFont(11))
	editor.detail.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	editor.detail.Send(sel("setPreferredMaxLayoutWidth:"), inner.Size.Width)
	setFrame(editor.detail, inner.Origin.X, inner.Origin.Y, inner.Size.Width, helpHeight)
	content.Send(sel("addSubview:"), editor.detail)
	return editor
}

func (editor *settingsAppRulePopover) update(mode sourceapp.Mode, secretHandling string) {
	disabled := mode.DisabledRules()
	for _, rule := range settingsAppRules {
		check := editor.checks[rule.mode]
		check.Send(sel("setState:"), boolInt(mode.Has(rule.mode)))
		check.Send(sel("setEnabled:"), !disabled.Has(rule.mode))
		help := rule.help
		if disabled.Has(rule.mode) {
			help = i18n.SettingsAppRuleCaptureConflict
		}
		check.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(help)))
		check.Send(sel("setToolTip:"), nsString(i18n.T(help)))
	}
	detail := i18n.SettingsAppRulePopoverHelp
	if disabled != 0 {
		detail = i18n.SettingsAppRuleCaptureConflict
	} else if secretHandling == "skip" {
		detail = i18n.SettingsAppRuleGlobalSkip
	}
	editor.detail.Send(sel("setStringValue:"), nsString(i18n.T(detail)))
}

func settingsAppRuleChanged(sender objc.ID) {
	view := settingsViews[sender]
	if view == nil || view.appRules == nil {
		return
	}
	rule := sourceapp.Mode(send[int64](sender, sel("tag")))
	if view.appRules.checks[rule] != sender {
		return
	}
	row := view.appRules.row
	current := view.apps[row].Mode
	next := current.WithRule(rule, send[int64](sender, sel("state")) == 1)
	if next == current {
		view.appRules.update(current, view.lastValues.SecretHandling)
		return
	}
	view.apps[row].Mode = next
	view.updateSourceAppRuleControls(row)
	view.emitSourceAppMode(row)
}

func (v *SettingsView) closeSourceAppRules() {
	if v.appRules == nil {
		return
	}
	for _, check := range v.appRules.checks {
		delete(settingsViews, check)
	}
	v.appRules.popover.Send(sel("close"))
	v.appRules.popover.Send(sel("release"))
	v.appRules = nil
}
