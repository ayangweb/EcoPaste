//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func (v *SettingsView) buildStorageSection(document objc.ID, top float64) {
	v.addSectionLabel(document, top, i18n.SettingsStorage)
	cardTop := top + 24
	card := objc.ID(classNSBox).Send(sel("new"))
	card.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 88}})
	card.Send(sel("setBoxType:"), int64(4))
	card.Send(sel("setTitlePosition:"), int64(0))
	card.Send(sel("setBorderWidth:"), 0.0)
	card.Send(sel("setFillColor:"), settingsCardFillColor())
	card.Send(sel("setCornerRadius:"), settingsCardRadius)
	document.Send(sel("addSubview:"), card)
	card.Send(sel("release"))

	rowTop := cardTop + 10
	v.addLabel(document, rowTop, i18n.SettingsDataDir)
	v.dataDir = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	v.dataDir.Send(sel("setFont:"), systemFont(11))
	v.dataDir.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	v.dataDir.Send(sel("setLineBreakMode:"), int64(4))
	v.dataDir.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: rowTop + 27},
		Size: CGSize{Width: settingsContentWidth - 2*settingsRowInset - 214, Height: 15}})
	document.Send(sel("addSubview:"), v.dataDir)

	v.change = objc.ID(class("NSButton")).Send(sel("buttonWithTitle:target:action:"),
		nsString(i18n.T(i18n.SettingsChange)), settingsTarget, sel("dataDirPressed:"))
	v.change.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: settingsContentX + settingsContentWidth - 166, Y: rowTop + 8},
		Size: CGSize{Width: 70, Height: 28}})
	document.Send(sel("addSubview:"), v.change)
	settingsViews[v.change] = v
	v.bindText(func() {
		v.change.Send(sel("setTitle:"), nsString(i18n.T(i18n.SettingsChange)))
	})

	v.restore = objc.ID(class("NSButton")).Send(sel("buttonWithTitle:target:action:"),
		nsString(i18n.T(i18n.SettingsRestoreDefault)), settingsTarget, sel("defaultDataDirPressed:"))
	v.restore.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: settingsContentX + settingsContentWidth - 166, Y: rowTop + 40},
		Size: CGSize{Width: 150, Height: 28}})
	document.Send(sel("addSubview:"), v.restore)
	settingsViews[v.restore] = v
	v.bindText(func() {
		v.restore.Send(sel("setTitle:"), nsString(i18n.T(i18n.SettingsRestoreDefault)))
	})
	top = cardTop + 88 + settingsGroupGap

	v.addSectionLabel(document, top, i18n.SettingsBackupIntro)
	cardTop = top + 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 56}})
	export := v.addPageButton(document, settingsContentX+settingsRowInset, cardTop+14, 136, 28,
		i18n.SettingsExportBackup, "exportBackupPressed:", i18n.SettingsBackupHint)
	export.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.SettingsBackupHint)))
	importButton := v.addPageButton(document, settingsContentX+settingsRowInset+144, cardTop+14, 136, 28,
		i18n.SettingsImportBackup, "importBackupPressed:", i18n.SettingsBackupHint)
	importButton.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.SettingsBackupHint)))
	top = cardTop + 56 + settingsGroupGap

	v.addSectionLabel(document, top, i18n.SettingsMaintenance)
	cardTop = top + 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 3 * settingsRowHeight}})
	for row := 1; row < 3; row++ {
		v.addCardSeparatorOffset(document, cardTop, float64(row)*settingsRowHeight)
	}
	v.addMaintenanceRow(document, cardTop, i18n.SettingsDataDir, i18n.SettingsOpen, "openDataDirPressed:")
	v.addMaintenanceRow(document, cardTop+settingsRowHeight, i18n.SettingsStorageUsage, i18n.SettingsView, "storageUsagePressed:")
	v.addMaintenanceRow(document, cardTop+2*settingsRowHeight, i18n.SettingsCleanCache, i18n.SettingsClean, "cleanCachePressed:")
}

// addMaintenanceRow places a label on the left and its action button on the
// right of a maintenance card row.
func (v *SettingsView) addMaintenanceRow(content objc.ID, rowTop float64, title, action i18n.Key, selector string) objc.ID {
	const buttonWidth = 80.0
	v.addLabelWidth(content, rowTop, title,
		settingsContentWidth-2*settingsRowInset-buttonWidth-12)
	button := v.addPageButton(content,
		settingsContentX+settingsContentWidth-settingsRowInset-buttonWidth,
		rowTop+(settingsRowHeight-28)/2, buttonWidth, 28, action, selector, "")
	button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(title)))
	v.bindText(func() {
		button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(title)))
	})
	return button
}
