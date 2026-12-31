//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPanelBatchNativeSelectionAndDispatch(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		var actions []presentation.BatchRequest
		p.cx = selectionTestEmitter(func(name string, data any) {
			if name == "batch" {
				actions = append(actions, data.(presentation.BatchRequest))
			}
			if name == "activateSingleClick" || name == "activateDoubleClick" {
				t.Error("selection triggered a click action")
			}
		})
		p.behavior.SingleClick = true
		p.SetProp("total", int64(4))
		for i := range p.rows {
			p.rows[i].CanDelete = true
		}
		p.selectMultiple(3, false, true)
		if p.multi.Len() != 2 || p.selection != "3" || !historyRowSelected(selectionTestCell(p, 0)) || !historyRowSelected(selectionTestCell(p, 3)) {
			t.Error("discontinuous selection not rendered")
		}
		if text := goString(p.footer.Send(sel("stringValue"))); text != i18n.Tf(i18n.SelectedCount, 2) {
			t.Errorf("footer = %q", text)
		}
		if send[bool](p.clearButton, sel("isHidden")) || !send[bool](p.clearButton, sel("isEnabled")) {
			t.Error("clear button should stay visible and enabled with a selection")
		}
		if tooltip := goString(p.clearButton.Send(sel("toolTip"))); tooltip != i18n.T(i18n.BatchDeleteTooltip) {
			t.Errorf("active clear tooltip = %q", tooltip)
		}
		if label := goString(p.clearButton.Send(sel("accessibilityLabel"))); label != i18n.T(i18n.CommonDelete) {
			t.Errorf("active clear label = %q", label)
		}
		header := layoutHeader(420, 560)
		toggleFrame := send[CGRect](p.multiToggle, sel("frame"))
		if toggleFrame.Origin.X != header.multiX || toggleFrame.Origin.Y != header.iconY ||
			toggleFrame.Size.Width != panelIconSize || toggleFrame.Size.Height != panelIconSize {
			t.Errorf("multi-select toggle frame = %+v, want header slot at %v,%v", toggleFrame, header.multiX, header.iconY)
		}
		if tooltip := goString(p.multiToggle.Send(sel("toolTip"))); tooltip != i18n.T(i18n.ExitSelectionTooltip) {
			t.Errorf("active toggle tooltip = %q", tooltip)
		}
		p.selectMultiple(1, true, false)
		p.refreshHistoryRow(2)
		if pos := selectionBadgePosition(viewWithTag(selectionTestCell(p, 2), rowOrderTag)); pos != 2 {
			t.Errorf("order badge = %d, want 2", pos)
		}
		if p.selection != "1" || historyRowFocused(selectionTestCell(p, 1)) || historyRowFocused(selectionTestCell(p, 2)) {
			t.Error("mouse selection should move the anchor without showing keyboard focus")
		}
		menu := objc.ID(class("NSMenu")).Send(sel("new"))
		defer menu.Send(sel("release"))
		p.populateBatchMenu(menu)
		if got := send[int64](menu, sel("numberOfItems")); got != 10 {
			t.Errorf("batch menu items = %d, want 10", got)
		}
		p.runPanelAction("activate", p.rows[1], false)
		if len(actions) != 1 || actions[0].Action != presentation.BatchPaste || !slices.Equal(actions[0].IDs, []string{"3", "2", "1"}) || actions[0].Reverse {
			t.Errorf("unexpected transfer %+v", actions)
			return
		}
		p.runPanelAction("activateReverse", p.rows[1], false)
		if len(actions) != 2 || actions[1].Action != presentation.BatchPaste || !actions[1].Reverse || !slices.Equal(actions[1].IDs, []string{"3", "2", "1"}) || !slices.Equal(actions[1].TransferIDs(), []string{"1", "2", "3"}) {
			t.Errorf("unexpected reverse transfer %+v", actions)
			return
		}
		p.runPanelAction("copyReverse", p.rows[1], false)
		if len(actions) != 3 || actions[2].Action != presentation.BatchCopy || !actions[2].Reverse {
			t.Errorf("unexpected reverse copy %+v", actions)
			return
		}
		p.selectMultiple(0, false, false)
		p.Command("selectionDone", actions[0].Token)
		if !p.multi.Active() || p.multi.Len() != 4 {
			t.Error("an older completion erased a new selection")
		}
		p.Command("cancelInteractions", nil)
		if p.multi.Active() || send[int64](p.table, sel("numberOfSelectedRows")) != 1 {
			t.Error("closing the panel did not restore single selection")
		}
		panelSelectionPressed(0, 0, p.multiToggle)
		if p.multi.Len() != 0 || !p.multi.Active() || send[int64](p.table, sel("numberOfSelectedRows")) != 0 {
			t.Error("explicit entry should start empty")
		}
		if send[bool](p.clearButton, sel("isHidden")) || send[bool](p.clearButton, sel("isEnabled")) {
			t.Error("empty selection should keep the delete button visible and disabled")
		}
		if tooltip := goString(p.clearButton.Send(sel("toolTip"))); tooltip != i18n.T(i18n.BatchDeleteTooltip) {
			t.Errorf("empty selection clear tooltip = %q", tooltip)
		}
		p.selectResults()
		if p.multi.Len() != 4 {
			t.Error("select-all did not select all four rows")
		}
		if !send[bool](p.clearButton, sel("isEnabled")) {
			t.Error("select-all did not enable the delete button")
		}
		newRows := append([]presentation.HistoryRow{{ID: "new", Kind: "text"}}, p.rows...)
		p.SetProp("rows", newRows)
		if p.multi.Position("new") != 0 || historyRowSelected(selectionTestCell(p, 0)) || !historyRowSelected(selectionTestCell(p, 1)) {
			t.Error("new clipboard record inherited an earlier selection")
		}
		p.SetProp("query", "next")
		if p.multi.Active() {
			t.Error("query change retained selection")
		}
		if !send[bool](p.clearButton, sel("isEnabled")) {
			t.Error("leaving selection did not re-enable clear history")
		}
		if tooltip := goString(p.clearButton.Send(sel("toolTip"))); tooltip != i18n.T(i18n.PanelClearHistory) {
			t.Errorf("restored clear tooltip = %q", tooltip)
		}
	})
}

func TestPanelBatchClearButtonDeletesSelectionOnly(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		var clears int
		p.cx = selectionTestEmitter(func(name string, _ any) {
			if name == "clearHistory" {
				clears++
			}
		})
		for i := range p.rows {
			p.rows[i].CanDelete = false
		}
		p.startSelection()
		p.refreshSelection()
		if send[bool](p.clearButton, sel("isHidden")) || send[bool](p.clearButton, sel("isEnabled")) {
			t.Fatal("empty selection should keep the delete button visible and disabled")
		}
		p.clearPressed()
		if clears != 0 {
			t.Fatal("empty selection triggered clear history")
		}
		p.selectMultiple(2, false, false)
		if !send[bool](p.clearButton, sel("isEnabled")) {
			t.Fatal("selected rows did not enable the delete button")
		}
		p.clearPressed()
		if clears != 0 {
			t.Fatal("delete selected triggered clear history")
		}
		p.endSelection()
		p.clearPressed()
		if clears != 1 {
			t.Fatalf("idle clear emitted %d clearHistory events, want 1", clears)
		}
	})
}

func TestPanelBatchKeyboardFocusAndBackgroundPrune(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		var actions []presentation.BatchRequest
		var selects []string
		p.cx = selectionTestEmitter(func(name string, data any) {
			switch name {
			case "batch":
				actions = append(actions, data.(presentation.BatchRequest))
			case "select":
				selects = append(selects, data.(string))
			}
		})
		p.behavior.SingleClick = true
		p.SetProp("total", int64(4))
		for i := range p.rows {
			p.rows[i].CanDelete = true
		}
		panelSelectionPressed(0, 0, p.multiToggle)
		if !p.multi.Active() || p.multi.Len() != 0 {
			t.Errorf("empty selection entry did not start selection mode")
			return
		}
		p.selectMultiple(0, false, false)
		selects = nil
		p.runPanelAction("nextRow", p.rows[0], false)
		if !p.multi.Active() || p.multi.Len() != 1 || p.multi.Position("0") != 1 || p.selection != "1" {
			t.Errorf("arrow focus changed selection: len=%d pos0=%d focus=%q", p.multi.Len(), p.multi.Position("0"), p.selection)
			return
		}
		if len(selects) != 1 || selects[0] != "1" {
			t.Errorf("focus change emitted selects %v", selects)
			return
		}
		if !historyRowFocused(selectionTestCell(p, 1)) || historyRowFocused(selectionTestCell(p, 0)) ||
			historyRowSelected(selectionTestCell(p, 1)) || !historyRowSelected(selectionTestCell(p, 0)) {
			t.Error("focus ring and checked cards diverged after arrow navigation")
		}
		p.runPanelAction("preview", p.rows[1], false)
		if !p.multi.Active() || p.multi.Len() != 2 || p.multi.Position("1") != 2 {
			t.Errorf("space did not toggle the focused unchecked row")
			return
		}
		p.runPanelAction("lastRow", p.rows[1], false)
		if p.multi.Len() != 2 || p.selection != "3" ||
			!historyRowFocused(selectionTestCell(p, 3)) || historyRowSelected(selectionTestCell(p, 3)) {
			t.Error("last-row navigation did not preserve checks while moving focus")
		}
		p.runPanelAction("activate", p.rows[3], false)
		if len(actions) != 1 || actions[0].Action != presentation.BatchPaste || !slices.Equal(actions[0].IDs, []string{"0", "1"}) {
			t.Errorf("paste dispatch after navigation = %+v", actions)
			return
		}

		replacement := []presentation.HistoryRow{
			{ID: "1", Kind: "text", Title: "match row 1"},
			{ID: "2", Kind: "text", Title: "match row 2"},
		}
		p.SetProp("rows", replacement)
		if p.selection != "2" || !p.multi.Active() || p.multi.Len() != 2 {
			t.Errorf("partial refresh erased off-page selection: len=%d focus=%q", p.multi.Len(), p.selection)
			return
		}
		p.SetProp("total", int64(2))
		if !p.multi.Active() || p.multi.Len() != 1 || p.multi.Position("1") != 1 || p.multi.Position("0") != 0 {
			t.Errorf("full refresh did not prune missing rows: len=%d", p.multi.Len())
			return
		}
		p.SetProp("rows", replacement[1:])
		p.SetProp("total", int64(1))
		if !p.multi.Active() || p.multi.Len() != 0 {
			t.Errorf("selection mode ended instead of retaining an empty selection")
			return
		}
		if text := goString(p.footer.Send(sel("stringValue"))); text != i18n.Tf(i18n.SelectedCount, 0) {
			t.Errorf("footer after prune = %q", text)
			return
		}
	})
}

func TestPanelBatchAddSelectionRowKeepsSelectionMode(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		p.SetProp("total", int64(4))
		if tooltip := goString(p.multiToggle.Send(sel("toolTip"))); tooltip != i18n.T(i18n.MultiSelectTooltip) {
			t.Errorf("idle multi-select tooltip = %q, want %q", tooltip, i18n.T(i18n.MultiSelectTooltip))
		}
		p.selectMultiple(0, false, false)
		p.addSelectionRow(2)
		if !p.multi.Active() || p.multi.Len() != 2 || p.multi.Position("0") != 1 || p.multi.Position("2") != 2 {
			t.Fatalf("right-click row was not added to the active selection")
		}
		p.addSelectionRow(2)
		if p.multi.Len() != 2 || p.multi.Position("2") != 2 {
			t.Fatal("right-clicking an already checked row changed the selection")
		}
		p.endSelection()
	})
}

func TestPanelBatchCustomShortcutsRouteToBatch(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		var actions []presentation.BatchRequest
		var activations []string
		p.cx = selectionTestEmitter(func(name string, data any) {
			switch name {
			case "batch":
				actions = append(actions, data.(presentation.BatchRequest))
			case "activate":
				activations = append(activations, data.(string))
			case "copy", "copyPlain", "toggleFavorite", "togglePinned", "delete":
				t.Errorf("customized shortcut leaked single action %q", name)
				return
			}
		})
		shortcuts := presentation.DefaultPanelShortcuts()
		shortcuts.Copy = "Alt+C"
		shortcuts.CopyPlain = "Alt+Shift+C"
		shortcuts.Paste = "Alt+V"
		shortcuts.Favorite = "Alt+F"
		shortcuts.Pin = "Alt+P"
		shortcuts.Delete = "Alt+Backspace"
		p.shortcuts = shortcuts
		p.SetProp("total", int64(4))
		p.selectResults()
		if p.multi.Len() != 4 {
			t.Errorf("select all did not fill selection")
			return
		}
		cases := []struct {
			key    uint16
			flags  uint64
			action string
			want   presentation.BatchAction
		}{
			{keyC, alternateModifier, "copy", presentation.BatchCopy},
			{keyC, alternateModifier | shiftModifier, "copyPlain", presentation.BatchCopy},
			{keyF, alternateModifier, "toggleFavorite", presentation.BatchFavorite},
			{keyP, alternateModifier, "togglePinned", presentation.BatchPin},
			{keyV, alternateModifier, "activate", presentation.BatchPaste},
		}
		for _, tc := range cases {
			action, handled := historyKeyActionWith(p.shortcuts, tc.key, tc.flags, p.rows[0])
			if !handled || action != tc.action {
				t.Errorf("key %d/%#x = %q, %v; want %q", tc.key, tc.flags, action, handled, tc.action)
				return
			}
			p.runPanelAction(action, p.rows[0], false)
			if len(actions) == 0 {
				t.Errorf("custom %s action emitted no batch request", tc.action)
				return
			}
			req := actions[len(actions)-1]
			if req.Action != tc.want || !slices.Equal(req.IDs, []string{"0", "1", "2", "3"}) {
				t.Errorf("custom %s dispatch = %+v", tc.action, req)
				return
			}
		}
		if action, handled := historyKeyActionWith(p.shortcuts, keyDelete, alternateModifier, p.rows[0]); !handled || action != "delete" {
			t.Errorf("custom delete shortcut = %q, %v", action, handled)
			return
		}
		p.handlePasteNth(key1)
		if len(activations) != 0 {
			t.Errorf("numbered paste activated a row during selection mode")
			return
		}
		p.Command("cancelInteractions", nil)
		p.handlePasteNth(key1)
		if !slices.Equal(activations, []string{"0"}) {
			t.Errorf("numbered paste after exiting selection = %v", activations)
			return
		}
	})
}
