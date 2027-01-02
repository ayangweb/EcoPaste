package i18n

import (
	"strings"
	"testing"
)

func TestClipboardWindowReferencesUseConsistentTerminology(t *testing.T) {
	keys := []Key{
		PanelShortcutClose,
		SettingsAppModeBlockWake,
		SettingsAppRuleBlockWakeHelp,
		SettingsAppRulePastePlainHelp,
		SettingsAppRulePopoverHelp,
		SettingsCopyThenHide,
		SettingsDefaultPinnedHint,
		SettingsInteractionIntro,
		SettingsUpdateOnReuseHint,
		SettingsMiddleClickOpen,
		SettingsMiddleClickOpenHint,
		SettingsMiddleClickActionHint,
		SettingsShortcutClose,
		SettingsShortcutPinWindow,
		SettingsSoundsHint,
		SettingsWindowHint,
		SettingsWindowOpen,
	}
	for _, check := range []struct {
		language Language
		want     string
		avoid    string
	}{
		{LanguageZhCN, "剪贴板窗口", "面板"},
		{LanguageEnUS, "clipboard window", "panel"},
	} {
		catalog := readCatalog(t, check.language)
		for _, key := range keys {
			text := strings.ToLower(catalog[string(key)])
			if !strings.Contains(text, check.want) || strings.Contains(text, check.avoid) {
				t.Errorf("%s %s should call the EcoPaste window %q: %q", check.language, key, check.want, text)
			}
		}
		// The surrounding section already names the clipboard window, so its
		// position row can use the shorter name that fits beside the popup.
		position := strings.ToLower(catalog[string(SettingsPosition)])
		window := "window"
		if check.language == LanguageZhCN {
			window = "窗口"
		}
		if !strings.Contains(position, window) || strings.Contains(position, check.avoid) {
			t.Errorf("%s position row should name the window: %q", check.language, position)
		}
	}
}

func TestWindowsClipboardHistoryHelpKeepsSystemReference(t *testing.T) {
	for _, check := range []struct {
		language Language
		want     string
	}{
		{LanguageZhCN, "Windows 系统剪贴板历史面板"},
		{LanguageEnUS, "Windows clipboard history"},
	} {
		text := readCatalog(t, check.language)[string(SettingsWinVHelp)]
		if !strings.Contains(text, check.want) {
			t.Errorf("%s Win+V help should name %q: %q", check.language, check.want, text)
		}
	}
}
