package desktopapp

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestDesktopMiddleClickSettingsStayIndependent(t *testing.T) {
	actions := []settings.MiddleClickAction{settings.MiddleClickDisabled, settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain}
	for _, open := range []bool{false, true} {
		for index, action := range actions {
			t.Run(fmt.Sprintf("open=%v/action=%s", open, action), func(t *testing.T) {
				store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := store.Update(map[string]any{"clipboard": map[string]any{"window": map[string]any{"middleClick": open}}}); err != nil {
					t.Fatal(err)
				}
				config := &desktopSettings{store: store}
				var notified []bool
				changes := 0
				config.onChanged = func() { changes++ }
				config.onMiddleClick = func(enabled bool) { notified = append(notified, enabled) }
				check := func(wantOpen bool, wantAction settings.MiddleClickAction, hooks int) {
					t.Helper()
					if values := config.Load(); values.MiddleClick != wantOpen || values.MiddleClickAction != string(wantAction) {
						t.Fatalf("loaded open=%v/action=%s; want %v/%s", values.MiddleClick, values.MiddleClickAction, wantOpen, wantAction)
					}
					if len(notified) != hooks {
						t.Fatalf("global hook updates=%d, want %d", len(notified), hooks)
					}
					reopened, err := settings.Open(store.Path())
					if err != nil {
						t.Fatal(err)
					}
					if cfg := reopened.Snapshot().Clipboard; cfg.Window.MiddleClick != wantOpen || cfg.Content.MiddleClickAction != wantAction {
						t.Fatalf("persisted open=%v/action=%s; want %v/%s", cfg.Window.MiddleClick, cfg.Content.MiddleClickAction, wantOpen, wantAction)
					}
				}
				if err := config.Apply("content.middleClickAction", string(action)); err != nil {
					t.Fatal(err)
				}
				check(open, action, 0)
				if err := config.Apply("window.middleClick", !open); err != nil {
					t.Fatal(err)
				}
				check(!open, action, 1)
				nextAction := actions[(index+1)%len(actions)]
				if err := config.Apply("content.middleClickAction", string(nextAction)); err != nil {
					t.Fatal(err)
				}
				check(!open, nextAction, 1)
				if changes != 3 || notified[0] != !open {
					t.Fatalf("settings notifications=%d, global hook states=%v; want 3, [%v]", changes, notified, !open)
				}
			})
		}
	}
}
