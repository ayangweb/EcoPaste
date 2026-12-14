//go:build darwin

package macos

import (
	"slices"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	settingsAppRowHeight = settingsRowHeight
	settingsAppIconInset = settingsRowInset
	settingsAppIconEdge  = 24.0
	settingsAppTextGap   = 10.0
	settingsAppTextInset = settingsAppIconInset + settingsAppIconEdge + settingsAppTextGap
	settingsAppNameTag   = 202
)

type settingsAppRowView struct {
	view    objc.ID
	name    objc.ID
	control objc.ID
}

var (
	registerSettingsAppsOnce sync.Once
	settingsAppsTarget       objc.ID
	settingsAppsHostClass    objc.Class
)

func (v *SettingsView) buildSourceAppsSection(document objc.ID, top float64) {
	registerSettingsAppsOnce.Do(registerSettingsAppsTargets)
	v.addSectionLabel(document, top, i18n.SettingsAppsSection)
	v.addInfoAfterText(document, settingsContentX+4, top+8, i18n.SettingsAppsSection,
		settingsSectionFont(), i18n.SettingsAppsIntro)

	v.appsDocument = document
	v.appsTop = top + 24
	v.appsHost = objc.ID(settingsAppsHostClass).Send(sel("new"))
	v.appsHost.Send(sel("setAutoresizesSubviews:"), false)
	setFrame(v.appsHost, settingsContentX, v.appsTop, settingsContentWidth, 0)
	document.Send(sel("addSubview:"), v.appsHost)
	v.appsHost.Send(sel("release"))
}

// settingsAppsEqual reports whether two app lists are identical, including
// each row's mode.
func settingsAppsEqual(a, b []presentation.SettingsApp) bool {
	return presentation.SettingsAppsEqual(a, b)
}

// settingsAppsSameIdentity reports whether two app lists describe the same rows
// in the same order, ignoring their mode.
func settingsAppsSameIdentity(a, b []presentation.SettingsApp) bool {
	return presentation.SettingsAppsSameIdentity(a, b)
}

// settingsAppChangedRows returns the rows whose mode differs.
func settingsAppChangedRows(current, next []presentation.SettingsApp) []int {
	return presentation.SettingsAppChangedRows(current, next)
}

// applyApps reconciles the ordinary settings rows with the loaded apps. A mode
// change only updates that row's controls; an app-list change rebuilds the rows
// and reflows the page height.
func (v *SettingsView) applyApps(values presentation.SettingsValues) {
	if v.appsHost != 0 && settingsAppsEqual(v.apps, values.Apps) {
		return
	}
	apps := append([]presentation.SettingsApp(nil), values.Apps...)
	if v.appsHost == 0 {
		v.apps = apps
		return
	}
	previous := v.apps
	if settingsAppsSameIdentity(previous, apps) {
		v.apps = apps
		for _, row := range settingsAppChangedRows(previous, apps) {
			v.updateSourceAppRuleControls(row)
		}
		return
	}
	v.rebuildSourceApps(apps)
}

// rebuildSourceApps replaces the rows inside the standard settings card.
func (v *SettingsView) rebuildSourceApps(apps []presentation.SettingsApp) {
	if v.appsHost == 0 {
		v.apps = apps
		return
	}
	v.discardSourceAppRows()
	subviews := send[objc.ID](v.appsHost, sel("subviews"))
	for i := int(send[uint](subviews, sel("count"))) - 1; i >= 0; i-- {
		view := send[objc.ID](subviews, sel("objectAtIndex:"), uint(i))
		view.Send(sel("removeFromSuperview"))
	}
	v.apps = apps

	height := float64(len(apps)) * settingsAppRowHeight
	if height > 0 {
		addSettingsListCard(v.appsHost, CGRect{
			Size: CGSize{Width: settingsContentWidth, Height: height},
		})
	}
	for i, app := range apps {
		rowTop := float64(i) * settingsAppRowHeight
		row := objc.ID(class("NSView")).Send(sel("new"))
		row.Send(sel("setAutoresizesSubviews:"), false)
		setFrame(row, 0, rowTop, settingsContentWidth, settingsAppRowHeight)

		icon := objc.ID(class("NSImageView")).Send(sel("new"))
		setFrame(icon, settingsAppIconInset, (settingsAppRowHeight-settingsAppIconEdge)/2,
			settingsAppIconEdge, settingsAppIconEdge)
		icon.Send(sel("setImageScaling:"), int64(3))
		icon.Send(sel("setAccessibilityElement:"), false)
		if app.IconPath != "" {
			icon.Send(sel("setImage:"), loadIconImage(app.IconPath))
		}
		row.Send(sel("addSubview:"), icon)
		icon.Send(sel("release"))

		name := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(app.Name))
		name.Send(sel("setTag:"), int64(settingsAppNameTag))
		name.Send(sel("setFont:"), systemFont(13))
		name.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("labelColor")))
		name.Send(sel("setLineBreakMode:"), int64(4))
		name.Send(sel("setMaximumNumberOfLines:"), int64(1))
		row.Send(sel("addSubview:"), name)

		summary, detail := settingsAppModeText(app.Mode)
		control := v.addSettingsButton(row, 0, (settingsAppRowHeight-settingsButtonHeight)/2, settingsButtonSpec{
			Text:      summary,
			Variant:   settingsButtonOutline,
			Icon:      "checklist",
			RightEdge: settingsContentWidth - settingsRowInset,
			Target:    settingsAppsTarget,
			Action:    "appRulesPressed:",
		})
		control.Send(sel("setTag:"), int64(i))
		control.Send(sel("setAccessibilityLabel:"), nsString(i18n.Tf(i18n.SettingsAppModeA11y, app.Name)))
		entry := settingsAppRowView{view: row, name: name, control: control}
		entry.layout(detail)
		v.appsRowViews = append(v.appsRowViews, entry)

		v.appsHost.Send(sel("addSubview:"), row)
		row.Send(sel("release"))

		if i > 0 {
			v.addSourceAppSeparator(rowTop)
		}
	}
	setFrame(v.appsHost, settingsContentX, v.appsTop, settingsContentWidth, height)
	v.updateAppsPageHeight()
}

func (v *SettingsView) discardSourceAppRows() {
	v.closeSourceAppRules()
	for _, row := range v.appsRowViews {
		discardSettingsButton(row.control)
		delete(settingsViews, row.control)
	}
	v.buttons = slices.DeleteFunc(v.buttons, func(button objc.ID) bool {
		return settingsButtons[button] == nil
	})
	v.appsRowViews = nil
}

func (v *SettingsView) addSourceAppSeparator(top float64) {
	separator := objc.ID(classNSBox).Send(sel("new"))
	separator.Send(sel("setBoxType:"), int64(2))
	separator.Send(sel("setTitlePosition:"), int64(0))
	separator.Send(sel("setBorderColor:"), settingsSeparatorColor())
	setFrame(separator, settingsRowInset, top-1, settingsContentWidth-2*settingsRowInset, 1)
	v.appsHost.Send(sel("addSubview:"), separator)
	separator.Send(sel("release"))
}

// updateAppsPageHeight recalculates the clipboard page after rows are added or
// removed, because the app list is loaded after the native tree is built.
func (v *SettingsView) updateAppsPageHeight() {
	if v.appsDocument == 0 {
		return
	}
	height := settingsMeasuredPageHeight(v.appsDocument)
	setFrame(v.appsDocument, 0, 0, settingsWidth, height)
	v.pageHeights["clipboard"] = height
	if v.currentTab == "clipboard" {
		v.resizeWindow(false)
	}
}

func (v *SettingsView) emitSourceAppMode(row int) {
	if row < 0 || row >= len(v.apps) {
		return
	}
	app := v.apps[row]
	v.cx.Emit("change", presentation.SettingsChange{
		Path:  presentation.SourceAppModePath,
		Value: presentation.SettingsAppSelection{ID: app.ID, Name: app.Name, Mode: app.Mode},
	})
}

func registerSettingsAppsTargets() {
	var err error
	settingsAppsHostClass, err = objc.RegisterClass("EcoPasteSettingsAppsHost", class("NSView"), nil, nil,
		[]objc.MethodDef{{Cmd: sel("isFlipped"), Fn: func(objc.ID, objc.SEL) bool { return true }}})
	if err != nil {
		panic(err)
	}
	target, err := objc.RegisterClass("EcoPasteSettingsAppsTarget", class("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("appRuleChanged:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			settingsAppRuleChanged(sender)
		}},
		{Cmd: sel("appRulesPressed:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			settingsAppRulesPressed(sender)
		}},
	})
	if err != nil {
		panic(err)
	}
	settingsAppsTarget = objc.ID(target).Send(sel("new"))
}
