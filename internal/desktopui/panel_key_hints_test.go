package desktopui

import (
	"fmt"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestKeyHintDigitForRow(t *testing.T) {
	want := []string{"", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", ""}
	for offset := -1; offset <= 10; offset++ {
		if got := keyHintDigitForRow(offset); got != want[offset+1] {
			t.Fatalf("keyHintDigitForRow(%d) = %q, want %q", offset, got, want[offset+1])
		}
	}
}

func TestPanelToolbarKeyHintsFollowModifier(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
	}
	var held atomic.Bool
	app := startPanel(t, Model{
		History:      history,
		OpenSettings: func() {},
		ModifierHeld: held.Load,
	})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Advance(20 * time.Millisecond)

	pin := "id:key-hint-history-pin-window"
	settings := "id:key-hint-history-open-settings"
	shortcuts := "id:key-hint-history-shortcuts-icon"
	group := "id:key-hint-group-add"
	for _, id := range []string{pin, settings, shortcuts, group} {
		if app.Exists(id) {
			t.Fatalf("%s showed before the modifier was held", id)
		}
	}

	held.Store(true)
	app.Advance(20 * time.Millisecond)
	for id, want := range map[string]string{
		pin:       keyHintPin,
		settings:  keyHintSettings,
		shortcuts: keyHintShortcuts,
		group:     keyHintNewGroup,
	} {
		view := app.Find(id)
		if view.Text != want {
			t.Fatalf("%s = %q, want %q", id, view.Text, want)
		}
	}
	if !app.Exists("id:history-pin-window") {
		t.Fatal("pin button disappeared while its key hint showed")
	}

	held.Store(false)
	app.Advance(20 * time.Millisecond)
	for _, id := range []string{pin, settings, shortcuts, group} {
		if app.Exists(id) {
			t.Fatalf("%s stayed after the modifier was released", id)
		}
	}
	if !app.Exists("id:history-row-one") {
		t.Fatal("history row disappeared after the key hints closed")
	}
}

func TestPanelRowKeyHintsFollowFirstVisibleRow(t *testing.T) {
	items := make([]presentation.HistoryItem, 0, 40)
	for i := 1; i <= 40; i++ {
		items = append(items, presentation.HistoryItem{
			ID:    fmt.Sprintf("entry-%03d", i),
			Kind:  "text",
			Title: fmt.Sprintf("Entry %03d", i),
		})
	}
	history := &fakeHistory{items: items}
	var held atomic.Bool
	app := startPanel(t, Model{History: history, ModifierHeld: held.Load})
	app.WaitFor("text:Entry 001", 2*time.Second)
	app.Advance(20 * time.Millisecond)

	held.Store(true)
	app.Advance(20 * time.Millisecond)
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("history-key-hint-entry-%03d", i)
		if got := app.Find("id:" + id).Text; got != strconv.Itoa(i) {
			t.Fatalf("%s = %q, want %q", id, got, strconv.Itoa(i))
		}
	}

	app.Scroll("id:history-list", 40000)
	app.Advance(20 * time.Millisecond)
	badges := map[string]string{}
	firstID := ""
	for i := 1; i <= 40; i++ {
		id := fmt.Sprintf("history-key-hint-entry-%03d", i)
		if !app.Exists("id:" + id) {
			continue
		}
		digit := app.Find("id:" + id).Text
		badges[id] = digit
		if digit == "1" {
			firstID = fmt.Sprintf("entry-%03d", i)
		}
	}
	if firstID == "" {
		t.Fatalf("no row showed the 1 badge after scrolling: %v", badges)
	}
	if firstID == "entry-001" {
		t.Fatalf("the 1 badge stayed pinned to the first row after scrolling: %v", badges)
	}
	if _, ok := badges["history-key-hint-entry-001"]; ok {
		t.Fatalf("first row kept its badge after scrolling away: %v", badges)
	}

	app.Key("mod+1")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		history.mu.Lock()
		pasted := history.pastedID
		history.mu.Unlock()
		if pasted == firstID {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	history.mu.Lock()
	pasted := history.pastedID
	history.mu.Unlock()
	if pasted != firstID {
		t.Fatalf("mod+1 pasted %q, want first visible row %q", pasted, firstID)
	}

	held.Store(false)
	app.Advance(20 * time.Millisecond)
	for id := range badges {
		if app.Exists("id:" + id) {
			t.Fatalf("%s stayed after the modifier was released", id)
		}
	}
}
