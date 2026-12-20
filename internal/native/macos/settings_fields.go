//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type settingsOption struct {
	Key   i18n.Key
	Title string
	Value string
}

// A separator occupies a menu index but never represents a setting value.
const popupSeparator = "-"

func addSettingsListCard(content objc.ID, frame CGRect) {
	card := objc.ID(classNSBox).Send(sel("new"))
	card.Send(sel("setFrame:"), frame)
	card.Send(sel("setBoxType:"), int64(4))
	card.Send(sel("setTitlePosition:"), int64(0))
	card.Send(sel("setBorderWidth:"), 0.0)
	card.Send(sel("setFillColor:"), settingsCardFillColor())
	card.Send(sel("setCornerRadius:"), settingsCardRadius)
	content.Send(sel("addSubview:"), card)
	card.Send(sel("release"))
}

func (v *SettingsView) addSwitch(content objc.ID, y float64, title i18n.Key, path string, get func(presentation.SettingsValues) bool) {
	v.addLabelWidth(content, y, title, settingsContentWidth-2*settingsRowInset-100)
	v.addSwitchControl(content, y, title, path, get)
}

func (v *SettingsView) addSwitchControl(content objc.ID, y float64, title i18n.Key, path string, get func(presentation.SettingsValues) bool) {
	control := objc.ID(class("NSSwitch")).Send(sel("new"))
	control.Send(sel("setControlSize:"), int64(2))
	control.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{
			X: settingsContentX + settingsContentWidth - settingsRowInset - settingsSwitchWidth,
			Y: y + (settingsRowHeight-settingsSwitchHeight)/2,
		},
		Size: CGSize{Width: settingsSwitchWidth, Height: settingsSwitchHeight},
	})
	control.Send(sel("setTarget:"), settingsTarget)
	control.Send(sel("setAction:"), sel("toggleChanged:"))
	control.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(title)))
	v.bindText(func() { control.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(title))) })
	v.addField(content, control, &settingsField{
		path: path, kind: "bool", control: control,
		get: func(s presentation.SettingsValues) any { return get(s) },
	})
}

func (v *SettingsView) addPopup(content objc.ID, y float64, title i18n.Key, path string, options []settingsOption, get func(presentation.SettingsValues) string) *settingsField {
	v.addLabel(content, y, title)
	control := newSettingsPopup(CGRect{
		Origin: CGPoint{
			X: settingsContentX + settingsContentWidth - settingsRowInset - settingsPopupMinWidth,
			Y: y + (settingsRowHeight-settingsPopupHeight)/2,
		},
		Size: CGSize{Width: settingsPopupMinWidth, Height: settingsPopupHeight},
	})
	control.Send(sel("setTarget:"), settingsTarget)
	control.Send(sel("setAction:"), sel("popupChanged:"))
	field := &settingsField{
		path: path, kind: "popup", control: control, options: make([]string, 0, len(options)),
		title: title, choices: options,
		get: func(s presentation.SettingsValues) any { return get(s) },
	}
	v.addField(content, control, field)
	v.bindText(func() {
		v.rebuildPopup(field)
	})
	v.populatePopup(field, "")
	return field
}

// layoutPopup keeps the control right aligned while sizing the collapsed
// capsule from its selected title.
func (v *SettingsView) layoutPopup(field *settingsField) {
	if field == nil || field.control == 0 {
		return
	}
	width := settingsPopupWidth(settingsPopupTitle(field.control))
	right := settingsContentX + settingsContentWidth - settingsRowInset
	if field.sound != nil {
		right = send[CGRect](field.sound.preview, sel("frame")).Origin.X - soundControlGap
		width = min(width, soundPopupMaxWidth)
	}
	frame := send[CGRect](field.control, sel("frame"))
	frame.Origin.X = right - width
	frame.Size.Width = width
	field.control.Send(sel("setFrame:"), frame)
}

// rebuildPopup retranslates a popup's static choices while keeping the
// selected value.
func (v *SettingsView) rebuildPopup(field *settingsField) {
	if field == nil || field.control == 0 {
		return
	}
	selected := ""
	if index := int(send[int64](field.control, sel("indexOfSelectedItem"))); index >= 0 && index < len(field.options) {
		selected = field.options[index]
	}
	v.populatePopup(field, selected)
}

func (v *SettingsView) populatePopup(field *settingsField, selected string) {
	field.control.Send(sel("removeAllItems"))
	field.options = field.options[:0]
	for _, choice := range field.choices {
		field.options = append(field.options, choice.Value)
		if choice.Value == popupSeparator {
			field.control.Send(sel("menu")).Send(sel("addItem:"), objc.ID(class("NSMenuItem")).Send(sel("separatorItem")))
			continue
		}
		field.control.Send(sel("addItemWithTitle:"), nsString(settingsOptionText(choice)))
	}
	field.control.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(field.title)))
	if selected != "" {
		selectPopup(field, selected)
	}
	v.layoutPopup(field)
}

func (v *SettingsView) addLabel(content objc.ID, y float64, title i18n.Key) {
	v.addLabelWidth(content, y, title, settingsContentWidth-2*settingsRowInset-260)
}

func (v *SettingsView) addLabelWidth(content objc.ID, y float64, title i18n.Key, width float64) {
	v.addLabelText(content, y, width, func() string { return i18n.T(title) })
}

func (v *SettingsView) addLabelText(content objc.ID, y, width float64, text func() string) objc.ID {
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(text()))
	label.Send(sel("setFont:"), systemFont(13))
	label.Send(sel("setLineBreakMode:"), int64(4))
	label.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: y + (settingsRowHeight-18)/2},
		Size:   CGSize{Width: width, Height: 18},
	})
	content.Send(sel("addSubview:"), label)
	v.bindText(func() {
		label.Send(sel("setStringValue:"), nsString(text()))
	})
	return label
}

func (v *SettingsView) addField(content, control objc.ID, field *settingsField) {
	field.tab = v.currentTab
	// textInput controls subclass NSView, whose tag property is read-only;
	// only switch and popup actions look their field up by tag.
	if field.kind != "text" {
		control.Send(sel("setTag:"), int64(len(v.fields)+1))
	}
	v.fields = append(v.fields, field)
	content.Send(sel("addSubview:"), control)
	settingsViews[control] = v
	control.Send(sel("release"))
}

func (v *SettingsView) fieldFor(sender objc.ID) *settingsField {
	tag := int(send[int64](sender, sel("tag")))
	if tag < 1 || tag > len(v.fields) {
		return nil
	}
	return v.fields[tag-1]
}
