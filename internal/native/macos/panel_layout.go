//go:build darwin

package macos

const (
	panelSidePadding  = 14.0
	panelFooterHeight = 30.0
	panelFooterText   = 16.0
	panelShortcutSize = 26.0

	// panelHeaderMargin is the visible gap the panel keeps around the
	// header row on every side: left of the search text, right of the
	// toolbar icons, above the row and between the row and the list.
	panelHeaderMargin = 16.0

	// panelIconInset is the layout inset that aligns a centered toolbar
	// icon with the header's visible margins.
	panelIconInset = 6.5

	// panelSearchInset is how far the text keeps from the top-left
	// corner of the borderless search field, which draws its glyphs just
	// under the frame's top edge.
	panelSearchInset = 2.0

	// panelSearchInkHeight is the height of the placeholder glyphs in the
	// search field at the panel's system font size.
	panelSearchInkHeight = 14.0

	// panelHeaderFrameMargin is the gap from the panel's edge to the
	// header row's icon frames: the row's top and the toolbar's last
	// button. The glyphs add panelIconInset on top of it.
	panelHeaderFrameMargin = panelHeaderMargin - panelIconInset

	// panelHeaderSearchMargin is the gap from the panel's left edge to
	// the search field's frame.
	panelHeaderSearchMargin = panelHeaderMargin - panelSearchInset

	// panelHeaderListGap keeps the same visible margin between the
	// toolbar icons and the first card as the panel keeps on the other
	// sides of the header row.
	panelHeaderListGap = panelHeaderMargin - panelIconInset - historyRowInsetY - rowLeadingInset

	panelIconSize   = 26.0
	panelSearchText = 22.0
	panelIconGap    = 2.0
	panelToolbarGap = 10.0
)

// headerLayout holds the geometry of the panel's header row: the search
// field, the toolbar buttons and the top edge of the list below.
type headerLayout struct {
	searchX        float64
	searchY        float64
	searchWidth    float64
	iconY          float64
	allX           float64
	favoriteX      float64
	clearX         float64
	filterX        float64
	settingsX      float64
	pinX           float64
	listTop        float64
	showCollection bool
}

// headerToolbar holds the x of the header's icon buttons, from the clear
// button on the left to the pin on the right.
type headerToolbar struct {
	clear    float64
	filter   float64
	settings float64
	pin      float64
}

func layoutPanel(p *Panel, width, height float64) {
	if p.background != 0 {
		setFrame(p.background, 0, 0, width, height)
	}

	header := layoutHeaderFor(width, height, p.compactCollections())
	setFrame(p.search, header.searchX, header.searchY, header.searchWidth, panelSearchText)
	if p.allButton != 0 {
		p.allButton.Send(sel("setHidden:"), !header.showCollection)
		setFrame(p.allButton, header.allX, header.iconY, panelIconSize, panelIconSize)
	}
	if p.favoriteButton != 0 {
		p.favoriteButton.Send(sel("setHidden:"), !header.showCollection)
		setFrame(p.favoriteButton, header.favoriteX, header.iconY, panelIconSize, panelIconSize)
	}
	setFrame(p.clearButton, header.clearX, header.iconY, panelIconSize, panelIconSize)
	setFrame(p.filterButton, header.filterX, header.iconY, panelIconSize, panelIconSize)
	setFrame(p.settingsButton, header.settingsX, header.iconY, panelIconSize, panelIconSize)
	setFrame(p.pin, header.pinX, header.iconY, panelIconSize, panelIconSize)

	layoutFooter(p, width)

	scrollY := panelFooterHeight + 4
	scrollHeight := header.listTop - scrollY
	setFrame(p.scroll, 0, scrollY, width, scrollHeight)
	if p.table != 0 {
		p.syncTableFrame()
	}

	layoutEmptyState(p, width, scrollY, scrollHeight)
	if p.notices != nil {
		p.notices.topInset = height - header.listTop
		p.notices.layout()
	}
}

func layoutFooter(p *Panel, width float64) {
	footerWidth := width - 2*panelSidePadding - panelShortcutSize - 8
	setFrame(p.footer, panelSidePadding, (panelFooterHeight-panelFooterText)/2,
		footerWidth, panelFooterText)
	setFrame(p.shortcutButton, width-panelSidePadding-panelShortcutSize,
		(panelFooterHeight-panelShortcutSize)/2, panelShortcutSize, panelShortcutSize)
}

// layoutHeader places the header row. The toolbar icons set the height of
// the row, the search text is centered on the same axis and the list
// starts one margin below, so the row keeps the same visible gap on all
// four sides.
func layoutHeader(width, height float64) headerLayout {
	return layoutHeaderFor(width, height, false)
}

// layoutHeaderFor places the header row with or without the compact
// collection buttons that sit between the search field and the clear button.
func layoutHeaderFor(width, height float64, compact bool) headerLayout {
	toolbar := headerToolbarX(width)
	headerTop := height - panelHeaderFrameMargin
	headerBottom := headerTop - panelIconSize
	// The placeholder is drawn just under the field's top edge, so the
	// field is placed to keep the text on the icons' axis.
	searchY := headerBottom + panelIconSize/2 + panelSearchInset +
		panelSearchInkHeight/2 - panelSearchText
	layout := headerLayout{
		searchX:     panelHeaderSearchMargin,
		searchY:     searchY,
		searchWidth: panelSearchWidth(width),
		iconY:       headerBottom,
		clearX:      toolbar.clear,
		filterX:     toolbar.filter,
		settingsX:   toolbar.settings,
		pinX:        toolbar.pin,
		listTop:     headerBottom - panelHeaderListGap,
	}
	if compact {
		layout.showCollection = true
		layout.favoriteX = toolbar.clear - panelIconGap - panelIconSize
		layout.allX = layout.favoriteX - panelIconGap - panelIconSize
		layout.searchWidth = layout.allX - panelHeaderSearchMargin - panelToolbarGap
	}
	return layout
}

// headerToolbarX places the icon buttons from the right edge inwards.
func headerToolbarX(width float64) headerToolbar {
	pin := width - panelHeaderFrameMargin - panelIconSize
	settings := pin - panelIconGap - panelIconSize
	filter := settings - panelIconGap - panelIconSize
	clear := filter - panelIconGap - panelIconSize
	return headerToolbar{clear: clear, filter: filter, settings: settings, pin: pin}
}

// panelSearchWidth leaves room for the clear, filter, settings and pin buttons.
func panelSearchWidth(width float64) float64 {
	return headerToolbarX(width).clear - panelHeaderSearchMargin - panelToolbarGap
}

func layoutEmptyState(p *Panel, width, scrollY, scrollHeight float64) {
	if send[bool](p.empty, sel("isHidden")) {
		return
	}
	const titleHeight = 17.0
	const detailHeight = 15.0
	hasDetail := !send[bool](p.emptyDetail, sel("isHidden"))
	blockHeight := titleHeight
	blockHeight += emptyKubaiIconSize + 8
	if hasDetail {
		blockHeight += 4 + detailHeight
	}
	top := scrollY + scrollHeight/2 + blockHeight/2
	top -= emptyKubaiIconSize
	for _, icon := range p.emptyIcons {
		if send[bool](icon.view, sel("isHidden")) {
			continue
		}
		setFrame(icon.view, (width-emptyKubaiIconSize)/2, top, emptyKubaiIconSize, emptyKubaiIconSize)
	}
	top -= 8
	top -= titleHeight
	setFrame(p.empty, 20, top, width-40, titleHeight)
	if hasDetail {
		top -= 4 + detailHeight
		setFrame(p.emptyDetail, 20, top, width-40, detailHeight)
	}
}
