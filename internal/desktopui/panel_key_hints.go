package desktopui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Toolbar and row shortcut badges follow the macOS key hint overlay: holding
// Ctrl (Command on macOS) swaps the toolbar glyphs for their shortcut letters
// and the first ten visible history rows' source icons for 1..9,0.
const (
	keyHintPin       = "P"
	keyHintSettings  = ","
	keyHintShortcuts = "K"
	keyHintNewGroup  = "N"

	keyHintPollInterval = 16 * time.Millisecond

	keyHintToolbarSize     = 16
	keyHintToolbarRadius   = 4
	keyHintToolbarFontSize = 11

	keyHintRowSize     = 20
	keyHintRowRadius   = 5
	keyHintRowFontSize = 12
)

type keyHintMetrics struct {
	size     core.Points
	radius   core.Points
	fontSize core.Points
}

var (
	toolbarKeyHint = keyHintMetrics{size: keyHintToolbarSize, radius: keyHintToolbarRadius, fontSize: keyHintToolbarFontSize}
	rowKeyHint     = keyHintMetrics{size: keyHintRowSize, radius: keyHintRowRadius, fontSize: keyHintRowFontSize}
)

// keyHintDigitForRow maps an offset from the first visible row to its badge,
// matching the macOS table's 1..9,0 shortcuts.
func keyHintDigitForRow(offset int) string {
	if offset < 0 || offset > 9 {
		return ""
	}
	if offset == 9 {
		return "0"
	}
	return string(rune('1' + offset))
}

func (s *historyState) firstVisibleRowIndex() int {
	if s.listRef != nil {
		if position, ok := s.listRef.ListPosition(); ok && position.Index >= 0 {
			return position.Index
		}
	}
	return 0
}

// modifierHeld reads the platform modifier source. Windows injects a native
// check because NSGo's held-key tracking ignores keys while a text field owns
// focus, and the panel autofocuses its search field.
func (s *panelState) modifierHeld(cx *core.Scope) bool {
	if s.model.ModifierHeld != nil {
		return s.model.ModifierHeld()
	}
	return core.KeyHeld(cx, "mod")
}

// startKeyHintPolling samples the modifier and the list's first visible row on
// a timer while the panel is active, then stops on hide. A timer avoids
// keeping the display frame loop running continuously.
func (s *panelState) startKeyHintPolling(cx *core.Scope) {
	if s.keyHintPolling != nil {
		return
	}
	s.syncKeyHints(cx)
	var poll func()
	poll = func() {
		if s.keyHintPolling == nil {
			return
		}
		s.syncKeyHints(s.scope)
		s.scope.Run(func() {
			s.keyHintPolling = s.scope.AfterFunc(keyHintPollInterval, poll)
		})
	}
	s.scope.Run(func() {
		s.keyHintPolling = s.scope.AfterFunc(keyHintPollInterval, poll)
	})
}

func (s *panelState) stopKeyHintPolling() {
	if s.keyHintPolling != nil {
		stop := s.keyHintPolling
		s.keyHintPolling = nil
		stop()
	}
	s.setKeyHintState(false, 0)
}

func (s *panelState) syncKeyHints(cx *core.Scope) {
	held := core.Untracked(cx, func() bool { return s.modifierHeld(cx) })
	first := 0
	if held {
		first = s.firstVisibleRowIndex()
	}
	s.setKeyHintState(held, first)
}

func (s *panelState) setKeyHintState(held bool, first int) {
	if s.keyHintHeld.Get() != held {
		s.keyHintHeld.Set(held)
	}
	if s.keyHintFirst.Get() != first {
		s.keyHintFirst.Set(first)
	}
}

func keyHintBackground(cx *core.Scope) core.Color {
	if cx.Env().Dark() {
		return ui.Alpha(core.RGB(0xFFFFFF), 0.22)
	}
	return ui.Alpha(core.RGB(0x000000), 0.82)
}

func keyHintBadge(cx *core.Scope, metrics keyHintMetrics, label func() string, testID string) core.Node {
	return core.View{
		Style: core.Style{
			Width:          core.Pt(metrics.size),
			Height:         core.Pt(metrics.size),
			CornerRadius:   metrics.radius,
			BorderCurve:    core.BorderCurveContinuous,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: keyHintBackground(cx)}
		},
		Children: []core.Node{core.Text{
			ContentFunc: label,
			TestID:      testID,
			MaxLines:    1,
			Style: core.Style{
				FontFamily: core.FontMonospace,
				FontSize:   metrics.fontSize,
				FontWeight: ui.Semibold,
				Color:      core.RGB(0xFFFFFF),
			},
		}},
	}
}

// hintedIcon swaps an icon for its shortcut badge while held is true.
func hintedIcon(held *core.Signal[bool], hint, testID string, icon func() core.Node) core.Node {
	if held == nil || hint == "" {
		return icon()
	}
	return core.Show{
		When: held.Get,
		Then: func(cx *core.Scope) core.Node {
			return keyHintBadge(cx, toolbarKeyHint, func() string { return hint }, testID)
		},
		Else: func(*core.Scope) core.Node {
			return icon()
		},
	}
}
