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
		Size: CGSize{Width: settingsContentWidth, Height: 2 * settingsRowHeight}})
	v.addCardSeparatorOffset(document, cardTop, settingsRowHeight)
	v.addActionRow(document, cardTop, settingsRowSpec{
		Title:    i18n.SettingsExportBackup,
		Action:   i18n.SettingsExportBackupAction,
		Help:     i18n.SettingsExportBackupHint,
		Selector: "exportBackupPressed:",
		Variant:  settingsButtonOutline,
	})
	v.addActionRow(document, cardTop+settingsRowHeight, settingsRowSpec{
		Title:    i18n.SettingsImportBackup,
		Action:   i18n.SettingsImportBackupAction,
		Help:     i18n.SettingsImportBackupHint,
		Selector: "importBackupPressed:",
		Variant:  settingsButtonOutline,
	})
	top = cardTop + 2*settingsRowHeight + settingsGroupGap

	v.addSectionLabel(document, top, i18n.SettingsMaintenance)
	cardTop = top + 24
	addSettingsListCard(document, CGRect{Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size: CGSize{Width: settingsContentWidth, Height: 3 * settingsRowHeight}})
	for row := 1; row < 3; row++ {
		v.addCardSeparatorOffset(document, cardTop, float64(row)*settingsRowHeight)
	}
	v.addActionRow(document, cardTop, settingsRowSpec{
		Title:    i18n.SettingsRevealDataDir,
		Action:   i18n.SettingsOpen,
		Selector: "openDataDirPressed:",
		Variant:  settingsButtonOutline,
	})
	v.addActionRow(document, cardTop+settingsRowHeight, settingsRowSpec{
		Title:    i18n.SettingsStorageUsage,
		Action:   i18n.SettingsView,
		Selector: "storageUsagePressed:",
		Variant:  settingsButtonOutline,
	})
	v.addActionRow(document, cardTop+2*settingsRowHeight, settingsRowSpec{
		Title:    i18n.SettingsCleanCache,
		Action:   i18n.SettingsClean,
		Selector: "cleanCachePressed:",
		Variant:  settingsButtonDestructive,
	})
}

// settingsRowSpec describes one card row: a title with an optional "?" hint on
// the leading edge and the capsule action that trails it.
type settingsRowSpec struct {
	Title    i18n.Key
	Action   i18n.Key
	Help     i18n.Key
	Selector string
	Variant  settingsButtonVariant
}

// addActionRow places a row title on the left, its optional hint and its
// capsule action on the right of a settings card row.
func (v *SettingsView) addActionRow(content objc.ID, rowTop float64, spec settingsRowSpec) objc.ID {
	const buttonWidth = 80.0
	v.addLabelWidth(content, rowTop, spec.Title,
		settingsContentWidth-2*settingsRowInset-buttonWidth-12)
	if spec.Help != "" {
		v.addInfoAfterText(content, settingsContentX+settingsRowInset,
			rowTop+settingsRowHeight/2, spec.Title, systemFont(13), spec.Help)
	}
	right := settingsContentX + settingsContentWidth - settingsRowInset
	button := v.addSettingsButton(content, 0, rowTop+(settingsRowHeight-settingsButtonHeight)/2, settingsButtonSpec{
		Title:     spec.Action,
		Action:    spec.Selector,
		Variant:   spec.Variant,
		A11y:      spec.Title,
		Width:     buttonWidth,
		RightEdge: right,
	})
	return button
}
