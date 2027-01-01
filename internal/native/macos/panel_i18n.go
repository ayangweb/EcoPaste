//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// applyLanguage retranslates the panel's persistent chrome in place; history
// rows are rebuilt from their raw items by the UI language prop.
func (p *Panel) applyLanguage(language string) {
	if language == "" || language == p.language {
		return
	}
	p.language = language
	p.search.Send(sel("setPlaceholderString:"), nsString(i18n.T(i18n.PanelSearchPlaceholder)))
	p.updatePinLabel()
	p.setControlLabel(p.filterButton, i18n.T(i18n.PanelFilter))
	p.setControlLabel(p.settingsButton, i18n.T(i18n.SettingsWindowTitle))
	p.setControlLabel(p.clearButton, i18n.T(i18n.PanelClearHistory))
	p.setControlLabel(p.shortcutButton, i18n.T(i18n.PanelShortcutsAction))
	p.table.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.PanelHistoryLabel)))
	if p.previewImage != 0 {
		p.previewImage.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.PreviewImageLabel)))
	}
	p.refreshShortcutHelp()
	if p.nav != nil {
		p.nav.refreshLanguage()
	}
	p.refreshGroupPopoverText()
	p.refreshNotePopoverText()
	p.refreshEditPopoverText()
	p.updateEmptyState()
	p.updateSelectionTools()
}

func (p *Panel) updatePinLabel() {
	label := i18n.T(i18n.PanelPinWindow)
	if p.pinned {
		label = i18n.T(i18n.PanelUnpinWindow)
	}
	p.setControlLabel(p.pin, label)
}

func (p *Panel) setControlLabel(control objc.ID, label string) {
	text := nsString(label)
	control.Send(sel("setAccessibilityLabel:"), text)
	control.Send(sel("setToolTip:"), text)
}

// refreshLanguage rebuilds the capsules after the category labels change.
func (n *panelNav) refreshLanguage() {
	n.syncItems()
	n.plus.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.PanelNewGroup)))
}
