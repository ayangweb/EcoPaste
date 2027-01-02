package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func panelCapsules(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	refs := make(map[string]*core.Ref)
	scrollRef := new(core.Ref)
	keepSelectionVisible := true
	pendingContext := false
	selectedID := func() string {
		if state.favoriteOnly.Get() {
			return "favorite"
		}
		return "group:" + state.groupID.Get()
	}
	reveal := func() {
		if ref := refs[selectedID()]; ref != nil {
			ref.Reveal(core.RevealOptions{Horizontal: core.ScrollAlignNearest})
		}
	}
	revealContext := func() {
		id := selectedID()
		ref := refs[id]
		if !pendingContext || ref == nil {
			return
		}
		// Measure after layout so newly mounted or renamed neighbors contribute
		// their current widths rather than the previous commit's frames.
		ref.Measure(func(_ core.Bounds, selected core.Bounds, ok bool) {
			if !ok || !pendingContext || selectedID() != id {
				return
			}
			viewport, ok := scrollRef.Bounds()
			if !ok {
				return
			}
			ids := []string{"group:", "favorite"}
			for _, group := range state.groups.Get() {
				ids = append(ids, "group:"+group.ID)
			}
			spans := make([]presentation.CollectionSpan, len(ids))
			index := -1
			for i, itemID := range ids {
				itemRef := refs[itemID]
				if itemRef == nil {
					return
				}
				box, mounted := itemRef.Bounds()
				if !mounted {
					return
				}
				spans[i] = presentation.CollectionSpan{Start: float64(box.Origin.X), End: float64(box.Origin.X + box.Size.Width)}
				if itemID == id {
					index = i
				}
			}
			target, ok := presentation.CollectionRevealSpan(spans, index, float64(viewport.Size.Width))
			if !ok {
				return
			}
			pendingContext = false
			ref.RevealBox(core.Bounds{
				Origin: core.Point{X: core.Points(target.Start) - selected.Origin.X},
				Size:   core.Size{Width: core.Points(target.End - target.Start), Height: selected.Size.Height},
			}, core.RevealOptions{Horizontal: core.ScrollAlignNearest})
		})
	}
	keepVisible := func(core.Bounds) {
		if pendingContext {
			revealContext()
		} else if keepSelectionVisible {
			reveal()
		}
	}
	recordVisibility := func(event core.ScrollEvent) {
		if event.Stale {
			return
		}
		// A real scroll takes priority over a selection still awaiting its
		// capsule, which can arrive later with an asynchronous group refresh.
		pendingContext = false
		ref := refs[selectedID()]
		if ref == nil {
			keepSelectionVisible = false
			return
		}
		selected, selectedOK := ref.Bounds()
		viewport, viewportOK := scrollRef.Bounds()
		if selectedOK && viewportOK {
			keepSelectionVisible = selected.Origin.X >= viewport.Origin.X-0.5 &&
				selected.Origin.X+selected.Size.Width <= viewport.Origin.X+viewport.Size.Width+0.5
		}
	}
	wrap := func(cx *core.Scope, id string, node core.Node) core.Node {
		ref := new(core.Ref)
		refs[id] = ref
		cx.Cleanup(func() {
			if refs[id] == ref {
				delete(refs, id)
			}
		})
		return core.View{
			Ref: ref, Style: core.Style{FlexShrink: core.NoShrink},
			OnLayout: func(bounds core.Bounds) {
				if selectedID() == id {
					keepVisible(bounds)
				}
			},
			Children: []core.Node{node},
		}
	}
	// Only a changed collection requests neighboring context. Layout maintenance
	// keeps the selection visible without restoring context after manual scrolls.
	cx.Effect(func() {
		_ = selectedID()
		keepSelectionVisible = true
		pendingContext = true
		cx.Post(revealContext)
	})
	groups := core.Show{
		When: func() bool { return len(state.groups.Get()) != 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID:   "group-capsules",
				OnLayout: keepVisible,
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: panelCapsuleGap, FlexShrink: core.NoShrink},
				Children: []core.Node{core.Each(state.groups.Get, func(group presentation.GroupOption) string { return group.ID },
					func(cx *core.Scope, group func() presentation.GroupOption, index func() int) core.Node {
						return core.Dynamic(func(cx *core.Scope) core.Node {
							value := group()
							return wrap(cx, "group:"+value.ID, groupCapsule(cx, state, value, index()))
						})
					})},
			}
		},
	}
	scroll := ui.ScrollView{
		Horizontal: true, TestID: "collection-scroll",
		Ref: scrollRef, OnScroll: recordVisibility,
		EdgeColor:    func() core.Color { return panelCapsuleRailSurface(colors.Now(), cx.Dark()) },
		Style:        core.Style{FlexGrow: 1, Height: core.Pct(100)},
		ContentStyle: core.Style{AlignItems: core.AlignCenter, Gap: panelCapsuleGap},
		Children: []core.Node{
			wrap(cx, "group:", segmentedButton(cx, segmentButtonSpec{
				dot:  func() core.Color { return panelTertiaryInk(colors.Now(), cx.Dark()) },
				text: func() string { return i18n.T(i18n.PanelAll) }, testID: "capsule-all",
				selected: func() bool { return !state.favoriteOnly.Get() && state.groupID.Get() == "" },
				onPress:  func() { state.setCollection("", false) },
			})),
			wrap(cx, "favorite", segmentedButton(cx, segmentButtonSpec{
				dot:  func() core.Color { return capsuleFavoriteDotColor(cx.Dark()) },
				text: func() string { return i18n.T(i18n.PanelFavorites) }, testID: "capsule-favorite",
				selected: state.favoriteOnly.Get,
				onPress:  func() { state.setCollection("", true) },
			})),
			groups,
		},
	}
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pct(100),
			Padding: core.Edges{Left: panelCapsuleRailPaddingLeft, Right: panelCapsuleRailPaddingRight, Top: 4, Bottom: 4},
			Gap:     panelCapsuleGap, FlexShrink: core.NoShrink},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pct(100)},
				OnLayout: keepVisible, Children: []core.Node{scroll}},
			core.View{TestID: "panel-new-group-slot", Style: core.Style{FlexShrink: core.NoShrink},
				Children: []core.Node{panelGroupAddButton(cx, state)}},
		},
	}
}
