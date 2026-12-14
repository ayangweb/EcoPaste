//go:build darwin

package macos

import (
	"slices"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/capture"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	settingsCaptureRowIdentifier = "ecopaste.settings-capture-row"
	settingsCaptureRowHeight     = 20.0
	// Keep the list two points inside the card border; the card itself leaves
	// the right column for the move buttons.
	settingsCaptureListWidth = settingsContentWidth - 108
)

var (
	registerSettingsCaptureOnce sync.Once
	settingsCaptureTarget       objc.ID
	settingsCaptureRowClass     objc.Class
	settingsCaptureByTable      = map[objc.ID]*SettingsView{}
)

func settingsCaptureTitle(key string) (string, bool) {
	switch capture.Kind(key) {
	case capture.Files:
		return i18n.T(i18n.KindFiles), true
	case capture.Image:
		return i18n.T(i18n.KindImage), true
	case capture.HTML:
		return i18n.T(i18n.SettingsCaptureHTML), true
	case capture.RTF:
		return i18n.T(i18n.SettingsCaptureRTF), true
	case capture.Text:
		return i18n.T(i18n.SettingsCaptureText), true
	}
	return "", false
}

// normalizedCaptureOrder resolves the persisted capture order into a complete,
// duplicate-free key list.
func normalizedCaptureOrder(values presentation.SettingsValues) []string {
	kinds := make([]capture.Kind, len(values.CaptureOrder))
	for i, value := range values.CaptureOrder {
		kinds[i] = capture.Kind(value)
	}
	order := capture.NormalizeOrder(kinds)
	result := make([]string, len(order))
	for i, kind := range order {
		result[i] = string(kind)
	}
	return result
}

func (v *SettingsView) selectedCaptureKey() string {
	if v.captureTable == 0 {
		return ""
	}
	row := int(send[int64](v.captureTable, sel("selectedRow")))
	if row < 0 || row >= len(v.captureOrder) {
		return ""
	}
	return v.captureOrder[row]
}

// applyCaptureOrder refreshes the capture-priority list only when its order
// actually changed, and keeps the scroll position and selection otherwise.
func (v *SettingsView) applyCaptureOrder(values presentation.SettingsValues) {
	order := normalizedCaptureOrder(values)
	if slices.Equal(order, v.captureOrder) {
		return
	}
	selectedKey := v.selectedCaptureKey()
	v.captureOrder = order
	if v.captureTable == 0 {
		return
	}
	v.captureTable.Send(sel("reloadData"))
	sizeSettingsTable(v.captureTable, settingsCaptureListWidth, settingsCaptureRowHeight, len(order))
	row := slices.Index(order, selectedKey)
	if row < 0 && len(order) > 0 {
		row = 0
	}
	selectSettingsRowNoScroll(v.captureTable, row)
	v.updateCaptureMoveButtons()
}

func (v *SettingsView) selectCaptureOrder(row int) {
	if v.captureTable == 0 || row < 0 || row >= len(v.captureOrder) {
		return
	}
	selectSettingsRow(v.captureTable, row)
	v.updateCaptureMoveButtons()
}

func (v *SettingsView) updateCaptureMoveButtons() {
	updateSettingsMoveButtons(v.captureTable, v.captureUp, v.captureDown, len(v.captureOrder))
}

func (v *SettingsView) moveCaptureOrder(delta int) {
	if v.captureTable == 0 {
		return
	}
	next, ok := moveSelectedRow(v.captureTable, v.captureOrder, delta)
	if !ok {
		return
	}
	v.captureTable.Send(sel("reloadData"))
	v.selectCaptureOrder(next)
	order := append([]string(nil), v.captureOrder...)
	v.cx.Emit("change", presentation.SettingsChange{Path: "capture.updateOrder", Value: order})
}

func (v *SettingsView) buildCapturePriorities(document objc.ID, top float64) float64 {
	registerSettingsCaptureOnce.Do(registerSettingsCaptureTargets)
	v.addSectionLabel(document, top, i18n.SettingsCaptureOrder)
	v.addInfoAfterText(document, settingsContentX+4, top+8, i18n.SettingsCaptureOrder,
		settingsSectionFont(), i18n.SettingsCaptureHint)
	top += 24

	const listHeight = 112.0
	card := CGRect{Origin: CGPoint{X: settingsContentX, Y: top},
		Size: CGSize{Width: settingsContentWidth - 104, Height: listHeight}}
	table := v.addSettingsListTable(document, card, settingsCaptureRowHeight,
		float64(card.Size.Width-4), "capture", i18n.SettingsCaptureOrder, settingsCaptureTarget)
	v.captureTable = table
	settingsCaptureByTable[table] = v
	v.bindText(func() { table.Send(sel("reloadData")) })

	buttonX := settingsContentX + settingsContentWidth - 90
	v.captureUp = v.addSettingsMoveButton(document,
		CGRect{Origin: CGPoint{X: buttonX, Y: top + 12}, Size: CGSize{Width: 90, Height: 28}},
		i18n.SettingsMoveUp, i18n.SettingsMoveUpA11y, "chevron.up", settingsCaptureTarget, "captureUpPressed:")
	v.captureDown = v.addSettingsMoveButton(document,
		CGRect{Origin: CGPoint{X: buttonX, Y: top + 48}, Size: CGSize{Width: 90, Height: 28}},
		i18n.SettingsMoveDown, i18n.SettingsMoveDownA11y, "chevron.down", settingsCaptureTarget, "captureDownPressed:")
	return top + listHeight + settingsGroupGap
}

func registerSettingsCaptureTargets() {
	var err error
	settingsCaptureRowClass, err = objc.RegisterClass("EcoPasteSettingsCaptureRow", class("NSTableCellView"), nil, nil,
		[]objc.MethodDef{{Cmd: sel("setFrameSize:"), Fn: func(self objc.ID, _ objc.SEL, size CGSize) {
			sendSuper[objc.ID](self, settingsCaptureRowClass, sel("setFrameSize:"), size)
			if title := self.Send(sel("viewWithTag:"), int64(1)); title != 0 {
				title.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: 8, Y: 2}, Size: CGSize{Width: size.Width - 16, Height: 17}})
			}
		}}})
	if err != nil {
		panic(err)
	}
	target, err := objc.RegisterClass("EcoPasteSettingsCaptureTarget", class("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("numberOfRowsInTableView:"), Fn: func(_ objc.ID, _ objc.SEL, table objc.ID) int64 {
			if v := settingsCaptureByTable[table]; v != nil {
				return int64(len(v.captureOrder))
			}
			return 0
		}},
		{Cmd: sel("tableView:viewForTableColumn:row:"), Fn: func(_ objc.ID, _ objc.SEL, table, _ objc.ID, row int64) objc.ID {
			v := settingsCaptureByTable[table]
			if v == nil || row < 0 || int(row) >= len(v.captureOrder) {
				return 0
			}
			cell := table.Send(sel("makeViewWithIdentifier:owner:"), nsString(settingsCaptureRowIdentifier), table)
			if cell == 0 {
				cell = newSettingsCaptureRow()
			}
			key := v.captureOrder[row]
			title, ok := settingsCaptureTitle(key)
			if !ok {
				title = key
			}
			if label := cell.Send(sel("viewWithTag:"), int64(1)); label != 0 {
				label.Send(sel("setStringValue:"), nsString(title))
				label.Send(sel("setAccessibilityLabel:"),
					nsString(i18n.Tf(i18n.SettingsPriorityLabel, row+1, title)))
			}
			return cell
		}},
		{Cmd: sel("tableViewSelectionDidChange:"), Fn: func(_ objc.ID, _ objc.SEL, notification objc.ID) {
			if notification == 0 {
				return
			}
			table := notification.Send(sel("object"))
			if v := settingsCaptureByTable[table]; v != nil {
				v.updateCaptureMoveButtons()
			}
		}},
		{Cmd: sel("captureUpPressed:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			if v := settingsViews[sender]; v != nil {
				v.moveCaptureOrder(-1)
			}
		}},
		{Cmd: sel("captureDownPressed:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			if v := settingsViews[sender]; v != nil {
				v.moveCaptureOrder(1)
			}
		}},
	})
	if err != nil {
		panic(err)
	}
	settingsCaptureTarget = objc.ID(target).Send(sel("new"))
}

func newSettingsCaptureRow() objc.ID {
	cell := objc.ID(settingsCaptureRowClass).Send(sel("new"))
	cell.Send(sel("setIdentifier:"), nsString(settingsCaptureRowIdentifier))

	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	title.Send(sel("setTag:"), int64(1))
	title.Send(sel("setFont:"), systemFont(13))
	title.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("labelColor")))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	cell.Send(sel("addSubview:"), title)

	return cell.Send(sel("autorelease"))
}
