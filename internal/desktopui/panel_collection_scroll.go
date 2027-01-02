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
	keepVisible := func(core.Bounds) {
		if keepSelectionVisible {
			reveal()
		}
	}
	recordVisibility := func(event core.ScrollEvent) {
		if event.Stale {
			return
		}
		ref := refs[selectedID()]
		if ref == nil {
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
			OnLayout: func(core.Bounds) {
				if selectedID() == id && keepSelectionVisible {
					reveal()
				}
			},
			Children: []core.Node{node},
		}
	}
	// Selection changes reveal only the new collection. Wheel scrolling and
	// identical group refreshes leave the reader's manual offset alone.
	cx.Effect(func() {
		_ = selectedID()
		keepSelectionVisible = true
		cx.Post(reveal)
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
