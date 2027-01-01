//go:build linux

package desktopapp

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestLinuxMiddleClickActionIsIndependentFromGlobalOpen(t *testing.T) {
	for _, open := range []bool{false, true} {
		for _, action := range []settings.MiddleClickAction{settings.MiddleClickDisabled, settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain} {
			t.Run(fmt.Sprintf("open=%v/action=%s", open, action), func(t *testing.T) {
				store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
				if err != nil {
					t.Fatal(err)
				}
				history := &linuxHistory{store: store}
				if _, err := store.Update(map[string]any{
					"clipboard": map[string]any{
						"window":  map[string]any{"middleClick": open},
						"content": map[string]any{"middleClickAction": string(action)},
					},
				}); err != nil {
					t.Fatal(err)
				}
				if got := history.PanelOptions().Behavior.MiddleClickAction; got != action {
					t.Fatalf("middle-click action=%s, want %s", got, action)
				}
			})
		}
	}
}
