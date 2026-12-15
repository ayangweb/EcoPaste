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

	right := settingsContentX + settingsContentWidth - settingsRowInset
	v.change = v.addSettingsButton(document, 0, rowTop+9, settingsButtonSpec{
		Title:     i18n.SettingsChange,
		Action:    "dataDirPressed:",
		Variant:   settingsButtonOutline,
		RightEdge: right,
	})
	v.restore = v.addSettingsButton(document, 0, rowTop+40, settingsButtonSpec{
		Title:     i18n.SettingsRestoreDefault,
		Action:    "defaultDataDirPressed:",
		Variant:   settingsButtonDestructive,
		RightEdge: right,
	})
	top = cardTop + 88 + settingsGroupGap

	v.addSectionLabel(document, top, i18n.SettingsBackupIntro)
	cardTop = top + 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 56}})
	backupWidth := (settingsContentWidth - 2*settingsRowInset - settingsButtonGap) / 2
	exportX := settingsContentX + settingsRowInset
	v.addSettingsButton(document, exportX, cardTop+16, settingsButtonSpec{
		Title:   i18n.SettingsExportBackup,
		Action:  "exportBackupPressed:",
		Variant: settingsButtonPrimary,
		Help:    i18n.SettingsBackupHint,
		Width:   backupWidth,
	})
	v.addSettingsButton(document, exportX+backupWidth+settingsButtonGap, cardTop+16, settingsButtonSpec{
		Title:   i18n.SettingsImportBackup,
		Action:  "importBackupPressed:",
		Variant: settingsButtonOutline,
		Help:    i18n.SettingsBackupHint,
		Width:   backupWidth,
	})
	top = cardTop + 56 + settingsGroupGap

	v.addSectionLabel(document, top, i18n.SettingsMaintenance)
	cardTop = top + 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 3 * settingsRowHeight}})
	for row := 1; row < 3; row++ {
		v.addCardSeparatorOffset(document, cardTop, float64(row)*settingsRowHeight)
	}
	v.addMaintenanceRow(document, cardTop, i18n.SettingsRevealDataDir, i18n.SettingsOpen,
		"openDataDirPressed:", settingsButtonOutline)
	v.addMaintenanceRow(document, cardTop+settingsRowHeight, i18n.SettingsStorageUsage, i18n.SettingsView,
		"storageUsagePressed:", settingsButtonOutline)
	v.addMaintenanceRow(document, cardTop+2*settingsRowHeight, i18n.SettingsCleanCache, i18n.SettingsClean,
		"cleanCachePressed:", settingsButtonDestructive)
}

// addMaintenanceRow places a label on the left and its capsule action on the
// right of a maintenance card row.
func (v *SettingsView) addMaintenanceRow(content objc.ID, rowTop float64, title, action i18n.Key, selector string, variant settingsButtonVariant) objc.ID {
	const buttonWidth = 80.0
	v.addLabelWidth(content, rowTop, title,
		settingsContentWidth-2*settingsRowInset-buttonWidth-12)
	right := settingsContentX + settingsContentWidth - settingsRowInset
	button := v.addSettingsButton(content, 0, rowTop+(settingsRowHeight-settingsButtonHeight)/2, settingsButtonSpec{
		Title:     action,
		Action:    selector,
		Variant:   variant,
		A11y:      title,
		Width:     buttonWidth,
		RightEdge: right,
	})
	return button
}
