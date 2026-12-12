//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func (v *SettingsView) buildSystemPage() {
	document := v.newPage("system")
	top := 18.0

	v.buildPermissionsSection(document, top)
	v.finishPage(document)
}

func (v *SettingsView) buildPermissionsSection(document objc.ID, top float64) {
	v.addSectionLabel(document, top, i18n.SettingsPermissionsSystem)
	v.addInfoAfterText(document, settingsContentX+4, top+8, i18n.SettingsPermissionsSystem,
		settingsSectionFont(), i18n.SettingsPermissionsIntro)
	cardTop := top + 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 2 * settingsPermissionRowHeight}})
	v.addCardSeparatorOffset(document, cardTop, settingsPermissionRowHeight)
	v.accessibilityStatus = v.addPermission(document, cardTop,
		i18n.SettingsAccessibility, i18n.SettingsAccessibilityDetail,
		"accessibilityPermissionPressed:")
	v.fullDiskStatus = v.addPermission(document, cardTop+settingsPermissionRowHeight,
		i18n.SettingsFullDisk, i18n.SettingsFullDiskDetail,
		"fullDiskAccessPermissionPressed:")
	top = cardTop + 2*settingsPermissionRowHeight + settingsGroupGap

	v.addSectionLabel(document, top, i18n.SettingsDiagnostics)
	top += 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: top},
		Size: CGSize{Width: settingsContentWidth, Height: 82}})
	versionLabel := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(diagnosticVersion()))
	versionLabel.Send(sel("setFont:"), systemFont(11))
	versionLabel.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	versionLabel.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: top + 12},
		Size: CGSize{Width: settingsContentWidth - 2*settingsRowInset, Height: 15}})
	document.Send(sel("addSubview:"), versionLabel)

	systemLabel := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(diagnosticSystemVersion()))
	systemLabel.Send(sel("setFont:"), systemFont(11))
	systemLabel.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	systemLabel.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: top + 30},
		Size: CGSize{Width: settingsContentWidth - 2*settingsRowInset, Height: 15}})
	document.Send(sel("addSubview:"), systemLabel)

	button := v.addPageButton(document, settingsContentX+settingsRowInset, top+49, 128, 25,
		i18n.SettingsCopyDiagnostics, "copyDiagnosticsPressed:", i18n.SettingsCopyDiagnosticsHelp)
	button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsCopyDiagnostics)))
	v.bindText(func() {
		button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsCopyDiagnostics)))
	})
	logsButton := v.addPageButton(document, settingsContentX+settingsRowInset+136, top+49, 148, 25,
		i18n.SettingsOpenLogDirectory, "openLogsPressed:", i18n.SettingsOpenLogDirectoryHelp)
	logsButton.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsOpenLogDirectory)))
	v.bindText(func() {
		logsButton.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsOpenLogDirectory)))
	})
	v.refreshPermissionLabels()
}
