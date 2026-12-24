package settings

import "github.com/ayangweb/EcoPaste/internal/shortcut"

// Settings mirrors config/settings.json. Omitted fields take their defaults.
type Settings struct {
	General    General    `json:"general"`
	Appearance Appearance `json:"appearance"`
	Shortcuts  Shortcuts  `json:"shortcuts"`
	Clipboard  Clipboard  `json:"clipboard"`
}

type General struct {
	AutoStart bool `json:"autoStart"`
	TrayIcon  bool `json:"trayIcon"`
}

type Appearance struct {
	Theme    Theme    `json:"theme"`
	Language Language `json:"language"`
}

type Theme string

const (
	ThemeAuto  Theme = "auto"
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
)

type Language string

const (
	LanguageAuto Language = "auto"
	LanguageZhCN Language = "zh-CN"
	LanguageEnUS Language = "en-US"
)

type Shortcuts struct {
	OpenClipboard  string `json:"openClipboard"`
	OpenPreference string `json:"openPreference"`
	// GlobalDisabled turns an individual global shortcut off while keeping its
	// stored binding. An empty stored binding is also treated as disabled for
	// settings written before the switch existed.
	GlobalDisabled map[string]bool `json:"globalDisabled,omitempty"`
	// App holds per-action adjustments for in-app panel shortcuts. Missing
	// actions keep their default binding.
	App map[string]shortcut.Override `json:"app,omitempty"`
}

type Clipboard struct {
	Capture   Capture   `json:"capture"`
	Content   Content   `json:"content"`
	Sounds    Sounds    `json:"sounds"`
	Display   Display   `json:"display"`
	Sensitive Sensitive `json:"sensitive"`
	History   History   `json:"history"`
	Window    Window    `json:"window"`
}

type Capture struct {
	MaxTextMB  uint32 `json:"maxTextMb"`  // 0 disables the limit.
	MaxImageMB uint32 `json:"maxImageMb"` // 0 disables the limit.
}

type Content struct {
	AutoPaste           AutoPaste `json:"autoPaste"`
	CopyThenHideWindow  bool      `json:"copyThenHideWindow"`
	ShowOriginalPreview bool      `json:"showOriginalPreview"`
	AutoFavorite        bool      `json:"autoFavorite"`
	ConfirmDelete       bool      `json:"confirmDelete"`
	Sort                Sort      `json:"sort"`
}

type AutoPaste string

const (
	AutoPasteDisabled         AutoPaste = "disabled"
	AutoPasteSingleClickPaste AutoPaste = "singleClickPaste"
	AutoPasteDoubleClickPaste AutoPaste = "doubleClickPaste"
	AutoPasteSingleClickCopy  AutoPaste = "singleClickCopy"
	AutoPasteDoubleClickCopy  AutoPaste = "doubleClickCopy"
)

type Sort string

const (
	SortCreatedAt Sort = "createdAtDesc"
	SortUpdatedAt Sort = "updatedAtDesc"
	SortUseCount  Sort = "useCountDesc"
)

type Sounds struct {
	Copy  Sound `json:"copy"`
	Paste Sound `json:"paste"`
}

// Sound keeps the imported file available when a built-in effect is selected.
type Sound struct {
	Enabled    bool        `json:"enabled"`
	Effect     SoundEffect `json:"effect"`
	CustomName string      `json:"customName"`
	CustomHash string      `json:"customHash"`
}

type SoundEffect string

const (
	SoundTap    SoundEffect = "tap"
	SoundDrop   SoundEffect = "drop"
	SoundChime  SoundEffect = "chime"
	SoundCustom SoundEffect = "custom"
)

// Display controls how much of each history item the panel shows.
type Display struct {
	Density Density `json:"density"`
}

type Density string

const (
	DensityCompact     Density = "compact"
	DensityStandard    Density = "standard"
	DensityComfortable Density = "comfortable"
)

// Metrics maps a density preset to the list layout it publishes.
func (d Density) Metrics() (textLines uint8, imageHeight uint16, fileCount uint8) {
	switch d {
	case DensityCompact:
		return 1, 40, 2
	case DensityComfortable:
		return 5, 100, 4
	default:
		return 3, 64, 3
	}
}

// Sensitive controls how detected passwords and keys are captured and shown.
type Sensitive struct {
	Handling SecretHandling `json:"handling"`
}

type SecretHandling string

const (
	// SecretHandlingSkip keeps detected secrets out of history.
	SecretHandlingSkip SecretHandling = "skip"
	// SecretHandlingMask stores secrets but masks them in the list and preview.
	SecretHandlingMask SecretHandling = "mask"
	// SecretHandlingShow stores and displays secrets without masking.
	SecretHandlingShow SecretHandling = "show"
)

// CollectsSecrets reports whether detected secrets are written to history.
func (s Sensitive) CollectsSecrets() bool { return s.Handling != SecretHandlingSkip }

// RedactsSecrets reports whether the list and preview mask secret content.
func (s Sensitive) RedactsSecrets() bool { return s.Handling != SecretHandlingShow }

type History struct {
	Retention    Retention `json:"retention"`
	MaxCount     uint32    `json:"maxCount"`
	MaxStorageMB uint32    `json:"maxStorageMb"`
}

type Retention struct {
	Value uint32        `json:"value"`
	Unit  RetentionUnit `json:"unit"`
}

type RetentionUnit string

const (
	RetentionHours   RetentionUnit = "hours"
	RetentionDays    RetentionUnit = "days"
	RetentionWeeks   RetentionUnit = "weeks"
	RetentionMonths  RetentionUnit = "months"
	RetentionForever RetentionUnit = "forever"
)

// Window controls where the panel opens and which browsing state it keeps.
type Window struct {
	Position WindowPosition `json:"position"`
	// ClearFiltersOnOpen resets the collection, content category, group and
	// search when the panel opens instead of restoring the previous ones.
	ClearFiltersOnOpen bool `json:"clearFiltersOnOpen"`
	ScrollToTopOnOpen  bool `json:"scrollToTopOnOpen"`
	// CompactCategories moves the All and Favorites switches into the search
	// header when no custom groups exist, hiding the category capsule row.
	CompactCategories bool `json:"compactCategories"`
}

type WindowPosition string

const (
	PositionRemember     WindowPosition = "remember"
	PositionFollowCursor WindowPosition = "followCursor"
	PositionCenter       WindowPosition = "center"
)

// Default returns the published defaults.
func Default() Settings {
	return Settings{
		General:    General{TrayIcon: true},
		Appearance: Appearance{Theme: ThemeAuto, Language: LanguageAuto},
		Shortcuts: Shortcuts{
			OpenClipboard:  shortcut.GlobalDefault(shortcut.GlobalOpenClipboard),
			OpenPreference: shortcut.GlobalDefault(shortcut.GlobalOpenPreference),
		},
		Clipboard: Clipboard{
			Capture: Capture{},
			Content: Content{
				AutoPaste:           AutoPasteDoubleClickPaste,
				ShowOriginalPreview: true,
				ConfirmDelete:       true,
				Sort:                SortUpdatedAt,
			},
			Sounds:    Sounds{Copy: Sound{Effect: SoundTap}, Paste: Sound{Effect: SoundDrop}},
			Display:   Display{Density: DensityStandard},
			Sensitive: Sensitive{Handling: SecretHandlingMask},
			History:   History{Retention: Retention{Unit: RetentionForever}},
			Window:    Window{Position: PositionFollowCursor},
		},
	}
}
