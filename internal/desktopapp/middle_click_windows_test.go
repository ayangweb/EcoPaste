//go:build windows

package desktopapp

import (
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestWindowsMiddleClickPlainPasteIsIndependentFromGlobalOpen(t *testing.T) {
	for _, open := range []bool{false, true} {
		for _, action := range []settings.MiddleClickAction{settings.MiddleClickDisabled, settings.MiddleClickPastePlain} {
			t.Run(fmt.Sprintf("open=%v/action=%s", open, action), func(t *testing.T) {
				history := newBehaviorHistory(t)
				if _, err := history.store.Update(map[string]any{
					"clipboard": map[string]any{
						"window":  map[string]any{"middleClick": open},
						"content": map[string]any{"middleClickAction": string(action)},
					},
				}); err != nil {
					t.Fatal(err)
				}
				if got, want := history.PanelOptions().Behavior.MiddleClickPastePlain, action == settings.MiddleClickPastePlain; got != want {
					t.Fatalf("plain middle-click paste=%v, want %v", got, want)
				}
			})
		}
	}
}
