//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func (v *SettingsView) buildStorageSection(document objc.ID, top float64) {
	_, cardTop := v.addSectionCard(document, top, i18n.SettingsStorage, 1)
	v.addDataDirRow(document, cardTop)
	top = cardTop + settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCard(document, top, i18n.SettingsBackupIntro, 2)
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

	_, cardTop = v.addSectionCard(document, top, i18n.SettingsMaintenance, 2)
	v.addActionRow(document, cardTop, settingsRowSpec{
		Title:    i18n.SettingsStorageUsage,
		Action:   i18n.SettingsView,
		Selector: "storageUsagePressed:",
		Variant:  settingsButtonOutline,
	})
	v.addActionRow(document, cardTop+settingsRowHeight, settingsRowSpec{
		Title:    i18n.SettingsCleanCache,
		Action:   i18n.SettingsClean,
		Selector: "cleanCachePressed:",
		Variant:  settingsButtonDestructive,
	})
}

func (v *SettingsView) addDataDirRow(document objc.ID, rowTop float64) {
	const (
		buttonGap = 8.0
		minWidth  = 68.0
	)
	centerY := rowTop + settingsRowHeight/2
	v.addLabelWidth(document, rowTop, i18n.SettingsDataDir, 80)
	v.dataDirHint = v.addInfoAfterText(document, settingsContentX+settingsRowInset, centerY,
		i18n.SettingsDataDir, systemFont(13), i18n.SettingsDataDirHint)

	y := centerY - settingsButtonHeight/2
	open := v.addSettingsButton(document, 0, y, settingsButtonSpec{
		Title:   i18n.SettingsOpen,
		Action:  "openDataDirPressed:",
		Variant: settingsButtonOutline,
		A11y:    i18n.SettingsRevealDataDir,
		Width:   minWidth,
	})
	change := v.addSettingsButton(document, 0, y, settingsButtonSpec{
		Title:   i18n.SettingsChange,
		Action:  "dataDirPressed:",
		Variant: settingsButtonOutline,
		Width:   minWidth,
	})
	v.restore = v.addSettingsButton(document, 0, y, settingsButtonSpec{
		Title:     i18n.SettingsRestoreDefault,
		Action:    "defaultDataDirPressed:",
		Variant:   settingsButtonDestructive,
		RightEdge: settingsContentX + settingsContentWidth - settingsRowInset,
	})
	// Reflow after all three titles have been measured in the new language.
	layout := func() {
		left := send[CGRect](v.restore, sel("frame")).Origin.X
		for _, button := range []objc.ID{change, open} {
			frame := send[CGRect](button, sel("frame"))
			left -= buttonGap + frame.Size.Width
			button.Send(sel("setFrameOrigin:"), CGPoint{X: left, Y: y})
		}
	}
	layout()
	v.bindText(layout)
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
