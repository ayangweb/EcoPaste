package ui

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/nsgo-dev/nsgo/core"
)

func TestSettingsNavigationHasLocalizedNativePages(t *testing.T) {
	want := []string{"general", "appearance", "clipboard", "interaction", "shortcuts", "data", "plugins", "about"}
	tabs := settingsTabs()
	if len(tabs) != len(want) {
		t.Fatalf("settings navigation has %d tabs; want %d", len(tabs), len(want))
	}
	for i, name := range want {
		if tabs[i].id != name {
			t.Errorf("settings tab %d = %q; want %q", i, tabs[i].id, name)
		}
		if title := macos.SettingsTabTitle(name); title == name {
			t.Errorf("settings tab %q has no localized native title", name)
		}
		if tabs[i].icon == nil {
			t.Errorf("settings tab %q has no icon", name)
		}
	}
}

type settingsShortcutModel struct {
	settingsNoticeModel
	suspended []bool
}

func (m *settingsShortcutModel) SuspendShortcuts(suspend bool) {
	m.suspended = append(m.suspended, suspend)
}

func TestSettingsWindowShortcutChangesAcceptRecording(t *testing.T) {
	posts := make(chan func(), 8)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(cx.Dispose)
	model := &settingsShortcutModel{}
	tree := core.NewTree(cx, core.ApproxTextEngine{})
	var native core.Native
	window := SettingsWindow(cx, model)
	tree.Mount(func(scope *core.Scope) core.Node {
		root := window(scope).(core.View)
		native = root.Children[1].(core.Native)
		return root
	})
	tree.Commit()
	for _, change := range []presentation.SettingsChange{
		{Path: "shortcuts.window.paste", Value: "Alt+J"},
		{Path: "shortcuts.window.delete.enabled", Value: true},
	} {
		native.OnEvent("change", change)
		runHistoryPost(t, posts)
		batch := tree.Commit()
		accepted := false
		if batch != nil {
			for _, item := range batch.Items {
				if item.Value == "shortcutAccepted" {
					accepted = true
				}
			}
		}
		if !accepted {
			t.Fatalf("window shortcut change %q did not accept recording", change.Path)
		}
	}
	if !slices.Equal(model.suspended, []bool{false, false}) {
		t.Fatalf("shortcut suspension after window edits = %v, want resumed after each edit", model.suspended)
	}
}

type settingsAppModel struct {
	settingsNoticeModel
	changes chan struct{}
	results chan error
	writes  []sourceapp.Mode
	saved   sourceapp.Mode
}

func (m *settingsAppModel) SourceAppsChanges() <-chan struct{} { return m.changes }

func (m *settingsAppModel) Load() presentation.SettingsValues {
	return presentation.SettingsValues{Apps: []presentation.SettingsApp{{ID: "editor", Mode: m.saved}}}
}

func (m *settingsAppModel) Apply(_ string, value any) error {
	selection := value.(presentation.SettingsAppSelection)
	m.writes = append(m.writes, selection.Mode)
	if err := <-m.results; err != nil {
		return err
	}
	m.saved = selection.Mode
	return nil
}

func TestSettingsSourceAppEditsStayOrderedAcrossRefreshAndClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		posts := make(chan func(), 8)
		cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
		defer cx.Dispose()
		model := &settingsAppModel{changes: make(chan struct{}, 1), results: make(chan error, 4)}
		defer close(model.results)
		window := SettingsWindow(cx, model)
		var native core.Native
		mount := func() *core.Scope {
			windowScope := cx.Child()
			tree := core.NewTree(windowScope, core.ApproxTextEngine{})
			tree.Mount(func(scope *core.Scope) core.Node {
				root := window(scope).(core.View)
				native = root.Children[1].(core.Native)
				return root
			})
			tree.Commit()
			return windowScope
		}
		current := mount()
		change := func(mode sourceapp.Mode) {
			native.OnEvent("change", presentation.SettingsChange{
				Path:  presentation.SourceAppModePath,
				Value: presentation.SettingsAppSelection{ID: "editor", Mode: mode},
			})
			synctest.Wait()
		}
		visible := func() sourceapp.Mode {
			return native.PropsFunc()["values"].(presentation.SettingsValues).Apps[0].Mode
		}
		first := sourceapp.ModeCopyPlain
		both := first | sourceapp.ModePastePlain
		change(first)
		change(both)
		if !slices.Equal(model.writes, []sourceapp.Mode{first}) {
			t.Fatalf("writes while first save is blocked = %v", model.writes)
		}
		model.changes <- struct{}{}
		runHistoryPost(t, posts)
		if visible() != both {
			t.Fatal("app-list refresh replaced a pending selection")
		}
		model.results <- nil
		runHistoryPost(t, posts)
		if visible() != both {
			t.Fatal("first save replaced a newer selection")
		}
		model.results <- errors.New("save failed")
		runHistoryPost(t, posts)
		if visible() != first {
			t.Fatal("failed save did not restore the persisted rules")
		}

		change(both)
		current.Dispose()
		current = mount()
		if visible() != both {
			t.Fatal("reopening before the save completed lost the pending selection")
		}
		change(sourceapp.ModeAllowed)
		if !slices.Equal(model.writes, []sourceapp.Mode{first, both, both}) {
			t.Fatalf("a reopened window overtook a pending edit: %v", model.writes)
		}
		model.results <- nil
		runHistoryPost(t, posts)
		current.Dispose()
		current = mount()
		if visible() != sourceapp.ModeAllowed {
			t.Fatal("the previous window overwrote the most recent choice")
		}
		model.results <- errors.New("rejected after close")
		runHistoryPost(t, posts)
		if visible() != both {
			t.Fatal("reopened window did not recover the last saved selection")
		}
		change(sourceapp.ModeAllowed)
		current.Dispose()
		model.results <- nil
		runHistoryPost(t, posts)
		synctest.Wait()
		if model.saved != sourceapp.ModeAllowed || !slices.Equal(model.writes, []sourceapp.Mode{first, both, both, sourceapp.ModeAllowed, sourceapp.ModeAllowed}) {
			t.Fatalf("writes after window closed = %v, saved %v", model.writes, model.saved)
		}
	})
}

type settingsSoundModel struct {
	settingsNoticeModel
	started     chan string
	importDone  chan struct{}
	previewDone chan struct{}
}

func (m *settingsSoundModel) Apply(path string, _ any) error {
	m.started <- path
	switch path {
	case "sounds.copy.import":
		<-m.importDone
	case "sounds.copy.preview":
		<-m.previewDone
	}
	return nil
}

func TestSoundPreviewWaitsForImportAndAllowsDisabling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		posts := make(chan func(), 8)
		cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
		defer cx.Dispose()
		model := &settingsSoundModel{started: make(chan string, 8), importDone: make(chan struct{}, 2), previewDone: make(chan struct{})}
		defer close(model.importDone)
		defer close(model.previewDone)
		window := SettingsWindow(cx, model)
		owner := cx.Child()
		tree := core.NewTree(owner, core.ApproxTextEngine{})
		var native core.Native
		tree.Mount(func(scope *core.Scope) core.Node {
			root := window(scope).(core.View)
			native = root.Children[1].(core.Native)
			return root
		})
		tree.Commit()
		change := func(path string) {
			native.OnEvent("change", presentation.SettingsChange{Path: path})
			synctest.Wait()
		}
		expect := func(want ...string) {
			t.Helper()
			synctest.Wait()
			var got []string
			for len(model.started) != 0 {
				got = append(got, <-model.started)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("started %v, want %v", got, want)
			}
		}
		change("sounds.copy.import")
		change("sounds.copy.preview")
		change("sounds.paste.enabled")
		expect("sounds.copy.import", "sounds.paste.enabled")
		model.importDone <- struct{}{}
		expect("sounds.copy.preview")
		change("sounds.copy.enabled")
		expect("sounds.copy.enabled")
		change("sounds.copy.import")
		change("sounds.copy.preview")
		owner.Dispose()
		model.importDone <- struct{}{}
		expect("sounds.copy.import")
	})
}
