//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func (v *SettingsView) buildGeneralPage() {
	document := v.newPage("general")
	top := 18.0

	_, cardTop := v.addSectionCard(document, top, i18n.SettingsStartup, 1)
	v.addSwitch(document, settingsRowTop(cardTop, 0), i18n.SettingsAutoStart, "general.autoStart",
		func(s presentation.SettingsValues) bool { return s.AutoStart })
	top = cardTop + settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCard(document, top, i18n.SettingsMenuBarGroup, 1)
	v.addSwitch(document, settingsRowTop(cardTop, 0), i18n.SettingsTrayIcon, "general.trayIcon",
		func(s presentation.SettingsValues) bool { return s.TrayIcon })
	top = cardTop + settingsRowHeight + settingsGroupGap

	v.buildPermissionsSection(document, top)
	v.finishPage(document)
}

func (v *SettingsView) buildPermissionsSection(document objc.ID, top float64) {
	v.addSectionLabel(document, top, i18n.SettingsPermissionsSystem)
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
	v.refreshPermissionLabels()
}

func settingsSectionFont() objc.ID {
	return objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), 11.0, 0.3)
}

func (v *SettingsView) addSectionLabel(content objc.ID, y float64, title i18n.Key) {
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(title)))
	label.Send(sel("setFont:"), settingsSectionFont())
	label.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	label.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + 4, Y: y},
		Size:   CGSize{Width: settingsContentWidth - 8, Height: 16},
	})
	content.Send(sel("addSubview:"), label)
	v.bindString(label, title)
}
