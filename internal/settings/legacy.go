package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// LegacyMigration reports what MigrateLegacyFile changed.
type LegacyMigration struct {
	Migrated       bool
	BackupPath     string
	ExcludedAppIDs []string
	Warnings       []string
}

// MigrateLegacyFile converts a 1.x settings file into the 2.0 shape. The
// original file is copied next to it before anything is rewritten. Files that
// already use the 2.0 shape are left untouched.
func MigrateLegacyFile(path string) (LegacyMigration, error) {
	var result LegacyMigration
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("read legacy settings: %w", err)
	}

	legacy, err := isLegacySettings(data)
	if err != nil {
		return result, err
	}
	if !legacy {
		return result, nil
	}

	var old legacySettings
	if err := json.Unmarshal(data, &old); err != nil {
		return result, fmt.Errorf("decode legacy settings: %w", err)
	}
	next, warnings := old.toSettings()
	result.ExcludedAppIDs = append([]string(nil), old.Clipboard.Filters.ExcludedAppIDs...)
	result.Warnings = warnings

	if err := validateDecoded(next); err != nil {
		return result, fmt.Errorf("validate migrated settings: %w", err)
	}
	backup, err := backupLegacySettings(path, data)
	if err != nil {
		return result, err
	}
	result.BackupPath = backup

	encoded, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return result, fmt.Errorf("encode migrated settings: %w", err)
	}
	if err := atomicfile.WriteFile(path, encoded, 0o644); err != nil {
		return result, fmt.Errorf("write migrated settings: %w", err)
	}
	result.Migrated = true
	return result, nil
}

// LegacyExcludedApps returns the source applications that 1.x settings asked
// the clipboard watcher to ignore. It checks the live settings file first and
// then the newest settings.legacy-*.json backup, so a crash between the
// database import and settings rewrite does not lose capture permissions.
func LegacyExcludedApps(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		ids, legacy, decodeErr := legacyExcludedApps(data)
		if decodeErr != nil {
			return nil, decodeErr
		}
		if legacy {
			return ids, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read legacy settings: %w", err)
	}

	base := strings.TrimSuffix(path, filepath.Ext(path))
	backups, err := filepath.Glob(base + ".legacy-*.json")
	if err != nil {
		return nil, fmt.Errorf("find legacy settings backups: %w", err)
	}
	sort.Strings(backups)
	for index := len(backups) - 1; index >= 0; index-- {
		data, err := os.ReadFile(backups[index])
		if err != nil {
			return nil, fmt.Errorf("read legacy settings backup: %w", err)
		}
		ids, legacy, err := legacyExcludedApps(data)
		if err != nil {
			return nil, err
		}
		if legacy {
			return ids, nil
		}
	}
	return nil, nil
}

func legacyExcludedApps(data []byte) ([]string, bool, error) {
	legacy, err := isLegacySettings(data)
	if err != nil {
		return nil, false, err
	}
	if !legacy {
		return nil, false, nil
	}
	var old legacySettings
	if err := json.Unmarshal(data, &old); err != nil {
		return nil, true, fmt.Errorf("decode legacy settings: %w", err)
	}
	return append([]string(nil), old.Clipboard.Filters.ExcludedAppIDs...), true, nil
}

func isLegacySettings(data []byte) (bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return false, fmt.Errorf("decode settings: %w", err)
	}
	raw, ok := root["clipboard"]
	if !ok {
		return false, nil
	}
	var clipboard map[string]json.RawMessage
	if err := json.Unmarshal(raw, &clipboard); err != nil {
		return false, fmt.Errorf("decode clipboard settings: %w", err)
	}
	_, hasFilters := clipboard["filters"]
	if hasFilters {
		return true, nil
	}
	var capture map[string]json.RawMessage
	if rawCapture, ok := clipboard["capture"]; ok {
		if err := json.Unmarshal(rawCapture, &capture); err != nil {
			return false, fmt.Errorf("decode capture settings: %w", err)
		}
		for _, key := range []string{"text", "html", "rtf", "image", "files"} {
			if _, exists := capture[key]; exists {
				return true, nil
			}
		}
	}
	var sensitive map[string]json.RawMessage
	if rawSensitive, ok := clipboard["sensitive"]; ok {
		if err := json.Unmarshal(rawSensitive, &sensitive); err != nil {
			return false, fmt.Errorf("decode sensitive settings: %w", err)
		}
		if _, exists := sensitive["collectSecrets"]; exists {
			return true, nil
		}
		if _, exists := sensitive["redactSecrets"]; exists {
			return true, nil
		}
	}
	var content map[string]json.RawMessage
	if rawContent, ok := clipboard["content"]; ok {
		if err := json.Unmarshal(rawContent, &content); err != nil {
			return false, fmt.Errorf("decode content settings: %w", err)
		}
		if _, exists := content["deleteConfirm"]; exists {
			return true, nil
		}
	}
	return false, nil
}

func backupLegacySettings(path string, data []byte) (string, error) {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	candidate := base + ".legacy-" + stamp + ".json"
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(candidate, data, 0o644); err != nil {
			return "", fmt.Errorf("backup legacy settings: %w", err)
		}
		return candidate, nil
	} else if err != nil {
		return "", fmt.Errorf("inspect legacy settings backup: %w", err)
	}
	for index := 1; ; index++ {
		candidate = fmt.Sprintf("%s.legacy-%s-%d.json", base, stamp, index)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(candidate, data, 0o644); err != nil {
				return "", fmt.Errorf("backup legacy settings: %w", err)
			}
			return candidate, nil
		} else if err != nil {
			return "", fmt.Errorf("inspect legacy settings backup: %w", err)
		}
	}
}

type legacySettings struct {
	General struct {
		AutoStart *bool `json:"autoStart"`
		TrayIcon  *bool `json:"trayIcon"`
	} `json:"general"`
	Appearance struct {
		Theme    string `json:"theme"`
		Language string `json:"language"`
	} `json:"appearance"`
	Shortcuts struct {
		OpenClipboard  string `json:"openClipboard"`
		OpenPreference string `json:"openPreference"`
	} `json:"shortcuts"`
	Clipboard struct {
		Capture struct {
			Text       *bool   `json:"text"`
			HTML       *bool   `json:"html"`
			RTF        *bool   `json:"rtf"`
			Image      *bool   `json:"image"`
			Files      *bool   `json:"files"`
			MaxTextMB  *uint32 `json:"maxTextMb"`
			MaxImageMB *uint32 `json:"maxImageMb"`
		} `json:"capture"`
		Content struct {
			AutoPaste           string `json:"autoPaste"`
			CopyPlain           *bool  `json:"copyPlain"`
			CopyThenHideWindow  *bool  `json:"copyThenHideWindow"`
			UpdateOnReuse       *bool  `json:"updateOnReuse"`
			ShowOriginalPreview *bool  `json:"showOriginalPreview"`
			AutoFavorite        *bool  `json:"autoFavorite"`
			DeleteConfirm       *bool  `json:"deleteConfirm"`
			Sort                string `json:"sort"`
		} `json:"content"`
		Display struct {
			TextMaxLines   *uint8  `json:"textMaxLines"`
			ImageMaxHeight *uint16 `json:"imageMaxHeight"`
			FileMaxCount   *uint8  `json:"fileMaxCount"`
		} `json:"display"`
		Sensitive struct {
			CollectSecrets *bool `json:"collectSecrets"`
			RedactSecrets  *bool `json:"redactSecrets"`
		} `json:"sensitive"`
		History struct {
			Retention *struct {
				Value uint32        `json:"value"`
				Unit  RetentionUnit `json:"unit"`
			} `json:"retention"`
			MaxCount *uint32 `json:"maxCount"`
		} `json:"history"`
		Window struct {
			Position          string `json:"position"`
			ScrollToTopOnOpen *bool  `json:"scrollToTopOnOpen"`
			SelectRangeOnOpen string `json:"selectRangeOnOpen"`
		} `json:"window"`
		Filters struct {
			ExcludedAppIDs []string `json:"excludedAppIds"`
		} `json:"filters"`
	} `json:"clipboard"`
}

func (old legacySettings) toSettings() (Settings, []string) {
	next := Default()
	var warnings []string

	if old.General.AutoStart != nil {
		next.General.AutoStart = *old.General.AutoStart
	}
	if old.General.TrayIcon != nil {
		next.General.TrayIcon = *old.General.TrayIcon
	}
	if theme := Theme(old.Appearance.Theme); validTheme(theme) {
		next.Appearance.Theme = theme
	}
	if language := Language(old.Appearance.Language); validLanguage(language) {
		next.Appearance.Language = language
	}
	if keys, ok := convertLegacyShortcut(old.Shortcuts.OpenClipboard); ok {
		next.Shortcuts.OpenClipboard = ShortcutBinding{Enabled: true, Keys: keys}
	} else if strings.TrimSpace(old.Shortcuts.OpenClipboard) != "" {
		warnings = append(warnings, fmt.Sprintf("legacy Open Clipboard shortcut %q is no longer supported; using the default", old.Shortcuts.OpenClipboard))
	}
	if keys, ok := convertLegacyShortcut(old.Shortcuts.OpenPreference); ok {
		next.Shortcuts.OpenPreference = ShortcutBinding{Enabled: true, Keys: keys}
	} else if strings.TrimSpace(old.Shortcuts.OpenPreference) != "" {
		warnings = append(warnings, fmt.Sprintf("legacy Open Settings shortcut %q is no longer supported; using the default", old.Shortcuts.OpenPreference))
	}
	if shortcut.Same(next.Shortcuts.OpenClipboard.Keys, next.Shortcuts.OpenPreference.Keys) {
		next.Shortcuts.OpenPreference = defaultBinding(shortcut.OpenPreference)
		warnings = append(warnings, "legacy shortcuts used the same combination; Open Settings restored to the default")
	}

	// 2.0 always records the most specific representation, so per-type filters
	// cannot be honored. Warn once rather than silently widening capture.
	for _, flag := range []*bool{
		old.Clipboard.Capture.Files, old.Clipboard.Capture.Image,
		old.Clipboard.Capture.HTML, old.Clipboard.Capture.RTF, old.Clipboard.Capture.Text,
	} {
		if flag != nil && !*flag {
			warnings = append(warnings, "legacy capture type filters are no longer configurable; every representation is captured")
			break
		}
	}
	if old.Clipboard.Capture.MaxTextMB != nil {
		next.Clipboard.Capture.MaxTextMB = clampMegabytes(*old.Clipboard.Capture.MaxTextMB)
	}
	if old.Clipboard.Capture.MaxImageMB != nil {
		next.Clipboard.Capture.MaxImageMB = clampMegabytes(*old.Clipboard.Capture.MaxImageMB)
	}

	if autoPaste := AutoPaste(old.Clipboard.Content.AutoPaste); validAutoPaste(autoPaste) {
		next.Clipboard.Content.AutoPaste = autoPaste
	}
	if old.Clipboard.Content.CopyPlain != nil && *old.Clipboard.Content.CopyPlain {
		warnings = append(warnings, "legacy copy-as-plain-text preference is no longer configurable; use the Copy as Plain Text action or source app rules")
	}
	if old.Clipboard.Content.CopyThenHideWindow != nil {
		next.Clipboard.Content.CopyThenHideWindow = *old.Clipboard.Content.CopyThenHideWindow
	}
	if old.Clipboard.Content.UpdateOnReuse != nil {
		next.Clipboard.Content.UpdateOnReuse = *old.Clipboard.Content.UpdateOnReuse
	}
	if old.Clipboard.Content.ShowOriginalPreview != nil && !*old.Clipboard.Content.ShowOriginalPreview {
		next.Clipboard.Content.NoteDisplay = NoteDisplayOnly
	}
	if old.Clipboard.Content.AutoFavorite != nil {
		next.Clipboard.Content.AutoFavorite = *old.Clipboard.Content.AutoFavorite
	}
	if old.Clipboard.Content.DeleteConfirm != nil {
		next.Clipboard.Content.ConfirmDelete = *old.Clipboard.Content.DeleteConfirm
	}
	if sort := Sort(old.Clipboard.Content.Sort); validSort(sort) {
		next.Clipboard.Content.Sort = sort
	}

	if density, ok := legacyDensity(old); ok {
		next.Clipboard.Display.Density = density
	}

	if old.Clipboard.Sensitive.CollectSecrets != nil || old.Clipboard.Sensitive.RedactSecrets != nil {
		collect := true
		redact := true
		if old.Clipboard.Sensitive.CollectSecrets != nil {
			collect = *old.Clipboard.Sensitive.CollectSecrets
		}
		if old.Clipboard.Sensitive.RedactSecrets != nil {
			redact = *old.Clipboard.Sensitive.RedactSecrets
		}
		switch {
		case !collect:
			next.Clipboard.Sensitive.Handling = SecretHandlingSkip
		case redact:
			next.Clipboard.Sensitive.Handling = SecretHandlingMask
		default:
			next.Clipboard.Sensitive.Handling = SecretHandlingShow
		}
	}

	if old.Clipboard.History.Retention != nil {
		if validRetentionUnit(old.Clipboard.History.Retention.Unit) {
			next.Clipboard.History.Retention = Retention{
				Value: old.Clipboard.History.Retention.Value,
				Unit:  old.Clipboard.History.Retention.Unit,
			}
		}
	}
	if old.Clipboard.History.MaxCount != nil {
		next.Clipboard.History.MaxCount = *old.Clipboard.History.MaxCount
	}
	if position := WindowPosition(old.Clipboard.Window.Position); validWindowPosition(position) {
		next.Clipboard.Window.Position = position
	}
	if old.Clipboard.Window.ScrollToTopOnOpen != nil {
		next.Clipboard.Window.ScrollToTopOnOpen = *old.Clipboard.Window.ScrollToTopOnOpen
	}
	if old.Clipboard.Window.SelectRangeOnOpen != "" {
		next.Clipboard.Window.ClearFiltersOnOpen = old.Clipboard.Window.SelectRangeOnOpen != "preserve"
	}
	return next, warnings
}

func legacyDensity(old legacySettings) (Density, bool) {
	textLines := old.Clipboard.Display.TextMaxLines
	imageHeight := old.Clipboard.Display.ImageMaxHeight
	fileCount := old.Clipboard.Display.FileMaxCount
	if textLines == nil && imageHeight == nil && fileCount == nil {
		return "", false
	}
	compact, comfortable := false, false
	if textLines != nil {
		compact = compact || *textLines <= 1
		comfortable = comfortable || *textLines >= 4
	}
	if imageHeight != nil {
		compact = compact || *imageHeight <= 40
		comfortable = comfortable || *imageHeight >= 90
	}
	if fileCount != nil {
		compact = compact || *fileCount <= 2
		comfortable = comfortable || *fileCount >= 4
	}
	switch {
	case compact:
		return DensityCompact, true
	case comfortable:
		return DensityComfortable, true
	default:
		return DensityStandard, true
	}
}

func clampMegabytes(value uint32) uint32 {
	if value > 1024 {
		return 1024
	}
	return value
}

func validTheme(theme Theme) bool {
	switch theme {
	case ThemeAuto, ThemeLight, ThemeDark:
		return true
	}
	return false
}

func validLanguage(language Language) bool {
	switch language {
	case LanguageAuto, LanguageZhCN, LanguageEnUS:
		return true
	}
	return false
}

func validAutoPaste(value AutoPaste) bool {
	switch value {
	case AutoPasteDisabled, AutoPasteSingleClickPaste, AutoPasteDoubleClickPaste,
		AutoPasteSingleClickCopy, AutoPasteDoubleClickCopy:
		return true
	}
	return false
}

func validSort(value Sort) bool {
	switch value {
	case SortCreatedAt, SortUpdatedAt, SortUseCount:
		return true
	}
	return false
}

func validRetentionUnit(value RetentionUnit) bool {
	switch value {
	case RetentionHours, RetentionDays, RetentionWeeks, RetentionMonths, RetentionForever:
		return true
	}
	return false
}

func validWindowPosition(value WindowPosition) bool {
	switch value {
	case PositionRemember, PositionFollowCursor, PositionCenter:
		return true
	}
	return false
}

// convertLegacyShortcut maps 1.x Tauri accelerator names to the current stored
// shortcut form. Unsupported legacy values fall back to the default binding.
func convertLegacyShortcut(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}
	parts := strings.Split(trimmed, "+")
	for index := 0; index < len(parts)-1; index++ {
		switch strings.ToLower(strings.TrimSpace(parts[index])) {
		case "cmd", "command":
			parts[index] = "Command"
		case "ctrl", "control":
			parts[index] = "Control"
		case "cmdorctrl", "commandorcontrol", "commandorctrl":
			parts[index] = shortcut.PrimaryModifier()
		case "option", "alt":
			parts[index] = "Alt"
		case "shift":
			parts[index] = "Shift"
		default:
			return "", false
		}
	}
	canonical, err := shortcut.Canonical(strings.Join(parts, "+"), shortcut.ScopeGlobal)
	if err != nil {
		return "", false
	}
	return canonical, true
}
