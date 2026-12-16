package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	PageHistory  = "history"
	PageSettings = "settings"
)

// App is the shared Windows/Linux interface. Its zero value is not ready to
// use; build it with a Model.
type App struct {
	Model Model
}

// Render builds the root view: a navigation sidebar beside the active page.
func (a App) Render(cx *core.Scope) core.Node {
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemAuto})
	colors := ui.ColorsOf(cx)
	cx.Effect(func() {
		i18n.Watch(cx)
		cx.SetTitle("EcoPaste")
	})
	if onFocusLost := a.Model.OnFocusLost; onFocusLost != nil {
		focused := false
		cx.Effect(func() {
			switch cx.Env().Lifecycle() {
			case core.LifecycleActive:
				focused = true
			case core.LifecycleInactive:
				if focused {
					focused = false
					onFocusLost()
				}
			default:
				focused = false
			}
		})
	}
	page := core.NewSignal(cx, PageHistory)
	if a.Model.Navigate != nil {
		navigation := a.Model.Navigate
		ctx := cx.Context()
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case next, open := <-navigation:
					if !open {
						return
					}
					if next != PageHistory && next != PageSettings {
						continue
					}
					cx.Post(func() {
						if ctx.Err() == nil {
							page.Set(next)
						}
					})
				}
			}
		}()
	}
	historyView := newHistoryPage(cx, a.Model)
	settingsView := newSettingsPage(cx, a.Model)

	sidebar := core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		current := page.Get()
		nav := func(id string, key i18n.Key) core.Node {
			variant := ui.ButtonGhost
			if current == id {
				variant = ui.ButtonTinted
			}
			return ui.Button{
				TextFunc: func() string { return i18n.T(key) },
				Variant:  variant,
				TestID:   "nav-" + id,
				Style:    core.Style{Width: core.Pct(100), JustifyContent: core.JustifyStart},
				OnPress:  func() { page.Set(id) },
			}
		}
		children := []core.Node{
			core.Text{Content: "EcoPaste", Style: core.Style{FontSize: 18, FontWeight: ui.Bold, Padding: core.Symmetric(6, 8)}},
			nav(PageHistory, i18n.PanelHistoryLabel),
			nav(PageSettings, i18n.SettingsWindowTitle),
		}
		if a.Model.Version != "" {
			children = append(children, core.View{
				Style: core.Style{AutoMargin: core.SideTop},
				Children: []core.Node{ui.Textf(func() string {
					return i18n.T(i18n.SettingsAboutVersion) + " " + a.Model.Version
				}, 11, ui.Regular, colors.Muted)},
			})
		}
		return core.View{
			Style: core.Style{Width: core.Pt(200), Padding: core.All(12), Gap: 4, BorderWidth: 1},
			StyleFunc: func() core.Style {
				return core.Style{Background: colors.Background(), BorderColor: colors.Border()}
			},
			Children: children,
		}
	})

	content := core.Dynamic(func(cx *core.Scope) core.Node {
		if page.Get() == PageSettings {
			return settingsView(cx)
		}
		return historyView(cx)
	})

	return core.View{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Direction: core.Row},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Background()}
		},
		Children: []core.Node{sidebar, content},
	}
}
