//go:build darwin

package macos

import (
	"strconv"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (v *SettingsView) buildClipboardPage() {
	document := v.newPage("clipboard")
	top := 18.0

	_, cardTop := v.addSectionCardInfo(document, top, i18n.SettingsCaptureTitle, i18n.SettingsCaptureHint, 3)
	v.addSwitch(document, settingsRowTop(cardTop, 0), i18n.SettingsKeepAllFormats, "capture.keepAllFormats",
		func(s presentation.SettingsValues) bool { return s.KeepAllFormats })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 0)+settingsRowHeight/2, i18n.SettingsKeepAllFormats,
		systemFont(13), i18n.SettingsKeepAllFormatsHint)
	v.addPopup(document, settingsRowTop(cardTop, 1), i18n.SettingsMaxText, "capture.maxTextMb",
		[]settingsOption{
			{Key: i18n.SettingsUnlimited, Value: "0"},
			{Title: "1 MB", Value: "1"},
			{Title: "2 MB", Value: "2"},
			{Title: "4 MB", Value: "4"},
			{Title: "8 MB", Value: "8"},
			{Title: "16 MB", Value: "16"},
			{Title: "32 MB", Value: "32"},
		}, func(s presentation.SettingsValues) string { return mbValue(s.MaxTextMB) })
	v.addPopup(document, settingsRowTop(cardTop, 2), i18n.SettingsMaxImage, "capture.maxImageMb",
		[]settingsOption{
			{Key: i18n.SettingsUnlimited, Value: "0"},
			{Title: "10 MB", Value: "10"},
			{Title: "25 MB", Value: "25"},
			{Title: "50 MB", Value: "50"},
			{Title: "100 MB", Value: "100"},
			{Title: "200 MB", Value: "200"},
		}, func(s presentation.SettingsValues) string { return mbValue(s.MaxImageMB) })
	top = cardTop + 3*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCard(document, top, i18n.SettingsHistoryTitle, 4)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsSort, "content.sort",
		[]settingsOption{
			{Key: i18n.SettingsSortRecent, Value: "updatedAtDesc"},
			{Key: i18n.SettingsSortCreated, Value: "createdAtDesc"},
			{Key: i18n.SettingsSortUseCount, Value: "useCountDesc"},
		}, func(s presentation.SettingsValues) string { return s.Sort })
	v.addPopup(document, settingsRowTop(cardTop, 1), i18n.SettingsRetention, "history.retention",
		[]settingsOption{
			{Key: i18n.SettingsRetentionForever, Value: "forever"},
			{Key: i18n.SettingsRetention1Day, Value: "1d"},
			{Key: i18n.SettingsRetention7Days, Value: "7d"},
			{Key: i18n.SettingsRetention1Month, Value: "1mo"},
			{Key: i18n.SettingsRetention3Months, Value: "3mo"},
			{Key: i18n.SettingsRetention1Year, Value: "365d"},
		}, func(s presentation.SettingsValues) string { return s.Retention })
	v.addPopup(document, settingsRowTop(cardTop, 2), i18n.SettingsMaxCount, "history.maxCount",
		[]settingsOption{
			{Key: i18n.SettingsUnlimited, Value: "0"},
			{Key: i18n.SettingsMaxCount500, Value: "500"},
			{Key: i18n.SettingsMaxCount1000, Value: "1000"},
			{Key: i18n.SettingsMaxCount2000, Value: "2000"},
			{Key: i18n.SettingsMaxCount5000, Value: "5000"},
			{Key: i18n.SettingsMaxCount10000, Value: "10000"},
		}, func(s presentation.SettingsValues) string { return maxCountValue(s.MaxCount) })
	v.addPopup(document, settingsRowTop(cardTop, 3), i18n.SettingsMaxStorage, "history.maxStorageMb",
		[]settingsOption{
			{Key: i18n.SettingsUnlimited, Value: "0"},
			{Title: "1 GB", Value: "1024"},
			{Title: "2 GB", Value: "2048"},
			{Title: "4 GB", Value: "4096"},
			{Title: "8 GB", Value: "8192"},
			{Title: "16 GB", Value: "16384"},
		}, func(s presentation.SettingsValues) string { return mbValue(s.MaxStorageMB) })
	top = cardTop + 4*settingsRowHeight + settingsGroupGap

	v.buildSourceAppsSection(document, top)
	v.finishPage(document)
}

func mbValue(mb uint32) string {
	return strconv.FormatUint(uint64(mb), 10)
}

func maxCountValue(count uint32) string {
	if count == 0 {
		return "0"
	}
	return strconv.FormatUint(uint64(count), 10)
}
