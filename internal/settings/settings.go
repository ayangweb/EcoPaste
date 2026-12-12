package settings

import "github.com/ayangweb/EcoPaste/internal/capture"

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
}

type Clipboard struct {
	Capture   Capture   `json:"capture"`
	Content   Content   `json:"content"`
	Display   Display   `json:"display"`
	Sensitive Sensitive `json:"sensitive"`
	History   History   `json:"history"`
	Search    Search    `json:"search"`
	Window    Window    `json:"window"`
}

type Capture struct {
	MaxTextMB  uint32         `json:"maxTextMb"`
	MaxImageMB uint32         `json:"maxImageMb"`
	Order      []capture.Kind `json:"order"`
}

type Content struct {
	AutoPaste           AutoPaste `json:"autoPaste"`
	CopyPlain           bool      `json:"copyPlain"`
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
	Retention Retention `json:"retention"`
	MaxCount  uint32    `json:"maxCount"`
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

type Search struct {
	ClearOnHide bool `json:"clearOnHide"`
}

type Window struct {
	Position          WindowPosition `json:"position"`
	RestoreSelection  bool           `json:"restoreSelection"`
	ScrollToTopOnOpen bool           `json:"scrollToTopOnOpen"`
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
		Shortcuts:  Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+X"},
		Clipboard: Clipboard{
			Capture: Capture{
				MaxTextMB: 4, MaxImageMB: 100,
				Order: capture.DefaultOrder(),
			},
			Content: Content{
				AutoPaste:           AutoPasteDoubleClickPaste,
				ShowOriginalPreview: true,
				ConfirmDelete:       true,
				Sort:                SortUpdatedAt,
			},
			Display:   Display{Density: DensityStandard},
			Sensitive: Sensitive{Handling: SecretHandlingMask},
			History:   History{Retention: Retention{Unit: RetentionForever}},
			Search:    Search{ClearOnHide: true},
			Window:    Window{Position: PositionFollowCursor, RestoreSelection: true, ScrollToTopOnOpen: true},
		},
	}
}
