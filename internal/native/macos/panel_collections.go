//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// navVisible reports whether the capsule window belongs on screen: compact
// categories replace it with the header icons only when no custom groups
// exist, since groups still need their capsules.
func (p *Panel) navVisible() bool {
	return !p.compactCollections()
}

// compactCollections reports whether the header's All and Favorites buttons
// replace the capsule window.
func (p *Panel) compactCollections() bool {
	return p.compactCategories && len(p.groups) == 0
}

// updateCollectionButtons shows or hides the header collection icons and tints
// the active collection with the accent color.
func (p *Panel) updateCollectionButtons() {
	if p.allButton == 0 || p.favoriteButton == 0 {
		return
	}
	show := p.compactCollections()
	p.allButton.Send(sel("setHidden:"), !show)
	p.favoriteButton.Send(sel("setHidden:"), !show)
	if !show {
		return
	}
	accent := objc.ID(classNSColor).Send(sel("controlAccentColor"))
	secondary := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	setTint := func(button objc.ID, selected bool) {
		if selected {
			button.Send(sel("setContentTintColor:"), accent)
		} else {
			button.Send(sel("setContentTintColor:"), secondary)
		}
	}
	setTint(p.allButton, p.groupID == "" && !p.favoriteOnly)
	setTint(p.favoriteButton, p.favoriteOnly)
}

// syncCompactCategories applies a compact-category change to the header, the
// capsule window and the panel placement without rebuilding the panel.
func (p *Panel) syncCompactCategories() {
	p.updateCollectionButtons()
	b := bounds(p.view)
	layoutPanel(p, b.Size.Width, b.Size.Height)
	window := p.view.Send(sel("window"))
	if window != 0 && send[bool](window, sel("isVisible")) {
		if p.nav != nil {
			p.nav.position()
		}
		syncNavVisibility(p)
		applyPlacement(p)
	}
}
