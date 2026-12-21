package menu

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/desktop"
)

func TestDesktopApplicationBuildsLocalizedMenu(t *testing.T) {
	cases := []struct {
		language string
		edit     string
		window   string
	}{
		{"en-US", "Edit", "Window"},
		{"zh-CN", "编辑", "窗口"},
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			i18n.SetLanguage(tc.language)
			items := DesktopApplication(tc.language, DesktopActions{
				OpenClipboard: func() {},
				Settings:      func() {},
				CheckUpdates:  func() {},
				Restart:       func() {},
				Quit:          func() {},
			})
			if len(items) != 3 {
				t.Fatalf("menu count %d, want 3", len(items))
			}
			if items[0].Label != "EcoPaste" || len(items[0].Items) == 0 {
				t.Fatalf("app menu = %#v", items[0])
			}
			if items[1].Label != tc.edit {
				t.Errorf("edit label = %q, want %q", items[1].Label, tc.edit)
			}
			if items[2].Label != tc.window {
				t.Errorf("window label = %q, want %q", items[2].Label, tc.window)
			}
		})
	}
}

func TestDesktopApplicationActionsAndRoles(t *testing.T) {
	i18n.SetLanguage("en-US")
	var opened, settings, updates, restarted, quit int
	items := DesktopApplication("en-US", DesktopActions{
		OpenClipboard: func() { opened++ },
		Settings:      func() { settings++ },
		CheckUpdates:  func() { updates++ },
		Restart:       func() { restarted++ },
		Quit:          func() { quit++ },
	})

	appItems := items[0].Items
	wantLabels := []string{
		i18n.T(i18n.TrayOpenClipboard),
		i18n.T(i18n.TrayCheckUpdates),
		i18n.T(i18n.TraySettings),
		i18n.T(i18n.TrayRestart),
		i18n.T(i18n.TrayQuit),
	}
	var labels []string
	for _, item := range appItems {
		if item.Separator {
			continue
		}
		labels = append(labels, item.Label)
		if item.Label == i18n.T(i18n.TraySettings) && item.Shortcut != "mod+," {
			t.Errorf("settings shortcut = %q, want mod+,", item.Shortcut)
		}
		if item.Label == i18n.T(i18n.TrayQuit) && item.Shortcut != "mod+q" {
			t.Errorf("quit shortcut = %q, want mod+q", item.Shortcut)
		}
		if item.OnSelect != nil {
			item.OnSelect()
		}
	}
	if len(labels) != len(wantLabels) {
		t.Fatalf("labels = %v, want %v", labels, wantLabels)
	}
	for i := range wantLabels {
		if labels[i] != wantLabels[i] {
			t.Fatalf("labels = %v, want %v", labels, wantLabels)
		}
	}
	if opened != 1 || updates != 1 || settings != 1 || restarted != 1 || quit != 1 {
		t.Fatalf("callbacks = %d,%d,%d,%d,%d, want 1 each", opened, updates, settings, restarted, quit)
	}

	editRoles := rolesOf(items[1].Items)
	for _, want := range []desktop.MenuRole{
		desktop.MenuUndo, desktop.MenuRedo, desktop.MenuCut,
		desktop.MenuCopy, desktop.MenuPaste, desktop.MenuSelectAll,
	} {
		if !editRoles[want] {
			t.Errorf("edit menu misses role %v", want)
		}
	}
	windowRoles := rolesOf(items[2].Items)
	for _, want := range []desktop.MenuRole{
		desktop.MenuMinimize, desktop.MenuZoom,
		desktop.MenuToggleFullScreen, desktop.MenuClose,
	} {
		if !windowRoles[want] {
			t.Errorf("window menu misses role %v", want)
		}
	}
}

func TestDesktopApplicationOmitsMissingActions(t *testing.T) {
	i18n.SetLanguage("en-US")
	items := DesktopApplication("en-US", DesktopActions{})
	if len(items[0].Items) != 0 {
		t.Fatalf("empty actions produced %#v", items[0].Items)
	}
	items = DesktopApplication("en-US", DesktopActions{Settings: func() {}})
	if len(items[0].Items) != 1 || items[0].Items[0].Label != i18n.T(i18n.TraySettings) {
		t.Fatalf("settings-only menu = %#v", items[0].Items)
	}
}
