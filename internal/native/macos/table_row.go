//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	historyRowInsetX   = 10.0
	historyRowInsetY   = 2.0
	historyRowRadius   = 10.0
	historyRowTextLeft = 15.0
	historyRowGap      = 11.0

	rowPadY            = 8.0
	titleLineHeight    = 16.0
	previewLineHeight  = 15.0
	detailLineHeight   = 14.0
	contentDetailGap   = 6.0
	previewTitleGap    = 2.0
	fileRowHeight      = 20.0
	fileRowGap         = 2.0
	fileRowIconSize    = 16.0
	fileRowIconTextGap = 6.0
	maxRowFiles        = 5

	// rowBadgeSize and rowBadgeGap match the Windows/Linux row badges: the
	// filled favorite and pin markers trail the metadata line.
	rowBadgeSize = 12.0
	rowBadgeGap  = 4.0
)

var (
	historyRowClass     objc.Class
	historyRowViewClass objc.Class

	associatedRowSelectedKey byte

	historyRowViewsOnce sync.Once
	historyRowViewsErr  error
)

// rowLayout is the per-cell render state the manual layout pass needs.
// NSTableCellView has no writable tag and layoutHistoryRow only receives
// the cell, so the state travels beside the view.
type rowLayout struct {
	hasPreview   bool
	titleText    string
	previewText  string
	detailText   string
	tokens       []string
	titleMax     int
	previewMax   int
	showImage    bool
	showColor    bool
	showFavorite bool
	showPinned   bool
	imageSize    CGSize
	maxImageH    float64
	files        []presentation.HistoryFile
	textHeights  rowTextHeights
	// measuredWidth is the content width textHeights were taken at. When it
	// matches the cell's width, layout reuses them instead of wrapping again.
	measuredWidth float64
}

var rowLayouts sync.Map // objc.ID -> *rowLayout

func storeRowLayout(cell objc.ID, layout *rowLayout) {
	rowLayouts.Store(cell, layout)
}

func rowLayoutFor(cell objc.ID) *rowLayout {
	if value, ok := rowLayouts.Load(cell); ok {
		return value.(*rowLayout)
	}
	return nil
}

func registerHistoryRowViews() error {
	historyRowViewsOnce.Do(func() {
		historyRowViewsErr = registerHistoryRowViewsClass()
	})
	return historyRowViewsErr
}

func registerHistoryRowViewsClass() error {
	var err error
	historyRowClass, err = objc.RegisterClass("EcoPasteHistoryRow", class("NSTableCellView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("dealloc"), Fn: func(self objc.ID, cmd objc.SEL) {
				for index := range maxRowFiles {
					clearFileKindIcon(viewWithTag(self, fileRowIconTag(index)))
				}
				rowLayouts.Delete(self)
				delete(rowHoverStates, self)
				sendSuper[objc.ID](self, historyRowClass, cmd)
			}},
			{Cmd: sel("setFrameSize:"), Fn: func(self objc.ID, _ objc.SEL, size CGSize) {
				sendSuper[objc.ID](self, historyRowClass, sel("setFrameSize:"), size)
				layoutHistoryRow(self, size)
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, historyRowClass, sel("viewDidChangeEffectiveAppearance"))
				applyHistoryRowText(self, historyRowSelected(self))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
			{Cmd: sel("drawRect:"), Fn: drawHistoryRowCard},
		})
	if err != nil {
		return err
	}
	if err = registerColorSwatchViewClass(); err != nil {
		return err
	}
	historyRowViewClass, err = objc.RegisterClass("EcoPasteHistoryRowView", class("NSTableRowView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawBackgroundInRect:"), Fn: func(objc.ID, objc.SEL, CGRect) {}},
			{Cmd: sel("drawSelectionInRect:"), Fn: func(objc.ID, objc.SEL, CGRect) {}},
			{Cmd: sel("drawSeparatorInRect:"), Fn: func(objc.ID, objc.SEL, CGRect) {}},
		})
	return err
}

func newHistoryRow() objc.ID {
	cell := objc.ID(historyRowClass).Send(sel("new"))
	cell.Send(sel("setIdentifier:"), nsString(rowIdentifier))

	icon := newRowImageView(rowIconTag)
	cell.Send(sel("addSubview:"), icon)
	icon.Send(sel("release"))

	swatch := newRowColorSwatch()
	swatch.Send(sel("setHidden:"), true)
	setRowColorSwatchView(cell, swatch)
	cell.Send(sel("addSubview:"), swatch)
	swatch.Send(sel("release"))

	image := newRowImageView(rowImageTag)
	image.Send(sel("setHidden:"), true)
	cell.Send(sel("addSubview:"), image)
	image.Send(sel("release"))

	title := newRowLabel(rowTitleTag, historyRowFontWeight(historyRowTitleSize, 0.2),
		objc.ID(classNSColor).Send(sel("labelColor")), true)
	cell.Send(sel("addSubview:"), title)

	preview := newRowLabel(rowPreviewTag, historyRowFont(historyRowPreviewSize),
		objc.ID(classNSColor).Send(sel("labelColor")), true)
	cell.Send(sel("addSubview:"), preview)

	detail := newRowLabel(rowDetailTag, historyRowFont(historyRowDetailSize),
		objc.ID(classNSColor).Send(sel("tertiaryLabelColor")), false)
	cell.Send(sel("addSubview:"), detail)

	favorite := newRowBadgeView(rowFavoriteTag, clipboardIconStarFilled)
	cell.Send(sel("addSubview:"), favorite)
	favorite.Send(sel("release"))
	pinned := newRowBadgeView(rowPinnedTag, clipboardIconPinFilled)
	cell.Send(sel("addSubview:"), pinned)
	pinned.Send(sel("release"))

	for index := 0; index < maxRowFiles; index++ {
		fileIcon := newRowImageView(fileRowIconTag(index))
		fileIcon.Send(sel("setHidden:"), true)
		cell.Send(sel("addSubview:"), fileIcon)
		fileIcon.Send(sel("release"))

		fileLabel := newRowLabel(fileRowLabelTag(index), historyRowFont(historyRowPreviewSize),
			objc.ID(classNSColor).Send(sel("labelColor")), false)
		fileLabel.Send(sel("setHidden:"), true)
		cell.Send(sel("addSubview:"), fileLabel)
	}

	// Quick-paste digit shown over the app icon while Command is held; added
	// last so it paints above the icon it replaces.
	hint := newKeyHintBadge("")
	setRowHintBadge(cell, hint)
	cell.Send(sel("addSubview:"), hint)
	hint.Send(sel("release"))

	return cell.Send(sel("autorelease"))
}

// associatedRowHintKey links a cell to the digit badge that overlays its app
// icon. The badge is a plain NSView, so it cannot carry a tag of its own.
var associatedRowHintKey byte

func setRowHintBadge(cell, badge objc.ID) {
	objcSetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowHintKey)),
		uintptr(badge), associationRetainNonatomic)
}

func rowHintBadge(cell objc.ID) objc.ID {
	return objc.ID(objcGetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowHintKey))))
}

func newRowImageView(tag int64) objc.ID {
	view := objc.ID(class("NSImageView")).Send(sel("new"))
	view.Send(sel("setTag:"), tag)
	view.Send(sel("setImageScaling:"), int64(0))
	view.Send(sel("setAccessibilityElement:"), false)
	return view
}

// newRowBadgeView builds a hidden inline indicator shown on the metadata line.
func newRowBadgeView(tag int64, icon clipboardIcon) objc.ID {
	view := newRowImageView(tag)
	view.Send(sel("setImage:"), clipboardIconImage(icon, rowBadgeSize))
	view.Send(sel("setHidden:"), true)
	return view
}

func newRowLabel(tag int64, font, color objc.ID, wrapping bool) objc.ID {
	var label objc.ID
	if wrapping {
		label = objc.ID(classNSTextField).Send(sel("wrappingLabelWithString:"), nsString(""))
		if titleCell := label.Send(sel("cell")); titleCell != 0 {
			titleCell.Send(sel("setWraps:"), true)
			titleCell.Send(sel("setTruncatesLastVisibleLine:"), true)
		}
	} else {
		label = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	}
	label.Send(sel("setTag:"), tag)
	label.Send(sel("setFont:"), font)
	label.Send(sel("setTextColor:"), color)
	label.Send(sel("setLineBreakMode:"), int64(4))
	label.Send(sel("setMaximumNumberOfLines:"), int64(1))
	label.Send(sel("setSelectable:"), false)
	return label
}

// fillHistoryRow paints one card. measurements optionally carries the label
// block the panel measured while sizing the list; tests and standalone callers
// omit it and measure inline.
func fillHistoryRow(cell objc.ID, row presentation.HistoryRow, display presentation.PanelDisplay, revealOriginal, selected bool,
	query string, offset int, hintsActive bool, measurements ...rowMeasurement) {
	var metrics rowMeasurement
	if len(measurements) > 0 {
		metrics = measurements[0]
	}
	title := viewWithTag(cell, rowTitleTag)
	preview := viewWithTag(cell, rowPreviewTag)
	imageView := viewWithTag(cell, rowImageTag)

	titleText, previewText, detailText := historyRowText(row, display, revealOriginal)
	noteMode := strings.TrimSpace(row.Note) != "" && display.ShowOriginal && !revealOriginal

	layout := &rowLayout{maxImageH: float64(display.ImageMaxHeight)}
	// The panel measured this row's labels while sizing the list; reuse that
	// block unless hover revealed another variant or the cell width differs.
	heights := metrics.normal
	if revealOriginal && metrics.revealed.valid {
		heights = metrics.revealed
	}
	if heights.valid && metrics.width > 0 {
		layout.textHeights = heights
		layout.measuredWidth = metrics.width
	}
	showImage := false
	if !noteMode && row.ImagePath != "" {
		if image := loadThumbnail(row.ImagePath); image != 0 {
			imageView.Send(sel("setImage:"), image)
			imageView.Send(sel("setContentTintColor:"), objc.ID(0))
			layout.imageSize = CGSize{Width: float64(row.ImageWidth), Height: float64(row.ImageHeight)}
			showImage = true
		}
	}
	files := row.Files
	if !noteMode && !showImage && row.Kind == "files" && row.ImagePath != "" {
		// A file can disappear between the model's metadata read and image load.
		// Preserve its saved icon and only strike names confirmed absent.
		if len(files) == 0 {
			files = []presentation.HistoryFile{{Name: filepath.Base(row.ImagePath), IsImage: true}}
		}
		if _, err := os.Stat(row.ImagePath); os.IsNotExist(err) {
			files = append([]presentation.HistoryFile(nil), files...)
			files[0].Missing = true
		}
	}
	fileCount := 0
	if !noteMode && !showImage && len(files) > 0 {
		fileCount = len(files)
		if fileCount > maxRowFiles {
			fileCount = maxRowFiles
		}
		layout.files = files[:fileCount]
	}
	textMode := !noteMode && !showImage && fileCount == 0
	if noteMode {
		previewText = ""
		textMode = true
	}

	layout.showImage = showImage
	layout.titleText = titleText
	layout.detailText = detailText
	layout.tokens = highlightTokens(query)
	layout.titleMax = 1
	layout.previewMax = 1
	if textMode {
		if previewText != "" && display.TextMaxLines > 1 {
			layout.hasPreview = true
			layout.titleMax = 1
			layout.previewMax = min(display.TextMaxLines-1, 4)
		} else {
			layout.titleMax = max(display.TextMaxLines, 1)
			previewText = ""
		}
		layout.previewText = previewText
	}

	title.Send(sel("setHidden:"), !textMode)
	preview.Send(sel("setHidden:"), !textMode || previewText == "")
	imageView.Send(sel("setHidden:"), !showImage)
	if !showImage {
		imageView.Send(sel("setImage:"), objc.ID(0))
	}

	weight := 0.2
	if row.Kind == "text" {
		weight = 0
	}
	title.Send(sel("setFont:"), historyRowFontWeight(historyRowTitleSize, weight))
	title.Send(sel("setMaximumNumberOfLines:"), int64(layout.titleMax))
	title.Send(sel("setLineBreakMode:"), int64(0))
	preview.Send(sel("setMaximumNumberOfLines:"), int64(layout.previewMax))
	preview.Send(sel("setLineBreakMode:"), int64(0))

	fillFileRows(cell, layout.files)
	layout.showColor = applyColorSwatch(cell, row, titleText == row.Title)
	if layout.showColor && layout.measuredWidth > 0 {
		layout.measuredWidth = max(layout.measuredWidth-rowColorTextInset(), 40)
	}
	layout.showFavorite = row.Favorite
	layout.showPinned = row.Pinned
	viewWithTag(cell, rowFavoriteTag).Send(sel("setHidden:"), !row.Favorite)
	viewWithTag(cell, rowPinnedTag).Send(sel("setHidden:"), !row.Pinned)

	storeRowLayout(cell, layout)
	applyHistoryRowText(cell, selected)
	setHistoryRowSelected(cell, selected)
	applySourceIcon(cell, row)
	setRowIconHintDigit(cell, keyHintDigitForRow(offset))
	applyRowIconHint(cell, hintsActive)
	layoutHistoryRow(cell, bounds(cell).Size)
}

// applySourceIcon puts the source application icon in the fixed left
// column. Rows without a stored icon fall back to the kind symbol.
func applySourceIcon(cell objc.ID, row presentation.HistoryRow) {
	icon := viewWithTag(cell, rowIconTag)
	if row.SourceIconPath != "" {
		if image := loadIconImage(row.SourceIconPath); image != 0 {
			icon.Send(sel("setImage:"), image)
			icon.Send(sel("setContentTintColor:"), objc.ID(0))
			return
		}
	}
	icon.Send(sel("setImage:"), symbolImage(row.Kind))
	icon.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
}

func viewWithTag(cell objc.ID, tag int64) objc.ID {
	return cell.Send(sel("viewWithTag:"), tag)
}

func fileRowIconTag(index int) int64  { return int64(rowFileIconBase + index) }
func fileRowLabelTag(index int) int64 { return int64(rowFileLabelBase + index) }

// applyHistoryRowText writes each label's text, color and search highlight
// for the current selection state. Selection changes the card's text color,
// so the attributed highlight has to be rebuilt too.
func applyHistoryRowText(cell objc.ID, selected bool) {
	title := viewWithTag(cell, rowTitleTag)
	preview := viewWithTag(cell, rowPreviewTag)
	detail := viewWithTag(cell, rowDetailTag)
	titleColor, previewColor, detailColor := historyRowTextColors(selected)
	for _, tag := range []int64{rowFavoriteTag, rowPinnedTag} {
		viewWithTag(cell, tag).Send(sel("setContentTintColor:"), detailColor)
	}

	layout := rowLayoutFor(cell)
	if layout == nil {
		title.Send(sel("setTextColor:"), titleColor)
		preview.Send(sel("setTextColor:"), previewColor)
		detail.Send(sel("setTextColor:"), detailColor)
		return
	}
	setRowLabelText(title, layout.titleText, layout.tokens, title.Send(sel("font")), titleColor)
	setRowLabelText(preview, layout.previewText, layout.tokens, preview.Send(sel("font")), previewColor)
	setRowLabelText(detail, layout.detailText, layout.tokens, detail.Send(sel("font")), detailColor)
	for index := 0; index < len(layout.files) && index < maxRowFiles; index++ {
		setFileRowLabelText(viewWithTag(cell, fileRowLabelTag(index)), layout.files[index], layout.tokens, selected)
	}
}

// historyRowTextColors is the normal and selected text palette for a card.
func historyRowTextColors(selected bool) (title, preview, detail objc.ID) {
	title = objc.ID(classNSColor).Send(sel("labelColor"))
	preview = objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	detail = objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	if !selected {
		detail = objc.ID(classNSColor).Send(sel("tertiaryLabelColor"))
	}
	if selected {
		title = objc.ID(classNSColor).Send(sel("alternateSelectedControlTextColor"))
		preview = title.Send(sel("colorWithAlphaComponent:"), 0.9)
		detail = title.Send(sel("colorWithAlphaComponent:"), 0.82)
	}
	return title, preview, detail
}

// historyRowText keeps a note as the card's default content while hovering
// temporarily reveals the copied content. The note lives in the content
// area only; the metadata line stays limited to type and time.
func historyRowText(row presentation.HistoryRow, display presentation.PanelDisplay, revealOriginal bool) (string, string, string) {
	note := strings.TrimSpace(row.Note)
	if note == "" {
		return row.Title, row.Preview, row.Detail
	}
	if display.ShowOriginal && revealOriginal {
		return row.Title, row.Preview, row.Detail
	}
	return i18n.T(i18n.NoteDetailPrefix) + note, "", row.Detail
}

const (
	historyRowIconSize    = 30.0
	historyRowTitleSize   = 13.0
	historyRowPreviewSize = 12.0
	historyRowDetailSize  = 11.0
	historyRowLineHeight  = 16.0
)

func historyRowFont(size float64) objc.ID {
	return historyRowFontWeight(size, 0)
}

func historyRowFontWeight(size, weight float64) objc.ID {
	return rowTextStyleFor(size, weight).font
}

type rowTextStyleKey struct {
	size   float64
	weight float64
}

// rowTextStyle keeps one retained label font beside the drawing attributes and
// line height needed to wrap text with it. Row height measurement runs for
// every visible row, so recreating these per call would dominate the cost.
type rowTextStyle struct {
	font       objc.ID
	attributes objc.ID
	lineHeight float64
}

var rowTextStyles = struct {
	sync.Mutex
	cache map[rowTextStyleKey]rowTextStyle
}{cache: make(map[rowTextStyleKey]rowTextStyle)}

func rowTextStyleFor(size, weight float64) rowTextStyle {
	key := rowTextStyleKey{size: size, weight: weight}
	rowTextStyles.Lock()
	if cached, ok := rowTextStyles.cache[key]; ok {
		rowTextStyles.Unlock()
		return cached
	}
	font := objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), size, weight).Send(sel("retain"))
	attributes := objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"),
		font, nsString("NSFont")).Send(sel("retain"))
	style := rowTextStyle{font: font, attributes: attributes, lineHeight: fontLineHeight(font)}
	rowTextStyles.cache[key] = style
	rowTextStyles.Unlock()
	return style
}
