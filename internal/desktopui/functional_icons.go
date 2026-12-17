package desktopui

import (
	letsicons "github.com/ayangweb/nsgo-iconify/icons/lets-icons"
	"github.com/ayangweb/nsgo-iconify/icons/tabler"
	"github.com/nsgo-dev/nsgo/core"
)

// The clipboard panel's functional icons mirror macOS clipboard_icons.go:
// Tabler for every glyph, except the window pin which uses Lets Icons' pin.
// Both sets share a 24×24 grid and a 2px stroke so the toolbar and menus keep
// one line weight. Display icons (settings, empty states and file kinds) stay
// Kubai as they do on macOS.
type functionalIcon = func() *core.SVG

var (
	iconPin          functionalIcon = letsicons.Pin
	iconPinFilled    functionalIcon = letsicons.PinFill
	iconFilter       functionalIcon = tabler.Filter
	iconSettings     functionalIcon = tabler.Settings
	iconTrash        functionalIcon = tabler.Trash
	iconKeyboard     functionalIcon = tabler.Keyboard
	iconPlus         functionalIcon = tabler.Plus
	iconStar         functionalIcon = tabler.Star
	iconStarFilled   functionalIcon = tabler.StarFilled
	iconCopy         functionalIcon = tabler.Copy
	iconClipboard    functionalIcon = tabler.Clipboard
	iconFileText     functionalIcon = tabler.FileText
	iconFolder       functionalIcon = tabler.Folder
	iconFolderOpen   functionalIcon = tabler.FolderOpen
	iconExternalLink functionalIcon = tabler.ExternalLink
	iconMail         functionalIcon = tabler.Mail
	iconPhoto        functionalIcon = tabler.Photo
	iconPhotoDown    functionalIcon = tabler.PhotoDown
	iconFiles        functionalIcon = tabler.Files
	iconPalette      functionalIcon = tabler.Palette
	iconNote         functionalIcon = tabler.Note
	iconPencil       functionalIcon = tabler.Pencil
	iconX            functionalIcon = tabler.X
	iconArrowRight   functionalIcon = tabler.ArrowRight
	iconChevronDown  functionalIcon = tabler.ChevronDown

	// The search field, preview overlay and group overflow are NSGo controls
	// without AppKit equivalents, so they use matching Tabler glyphs.
	iconSearch  functionalIcon = tabler.Search
	iconCircleX functionalIcon = tabler.CircleX
	iconDots    functionalIcon = tabler.Dots
)

const (
	panelToolbarIconSize core.Points = 16
	panelNavIconSize     core.Points = 16
	panelPillIconSize    core.Points = 15
)
