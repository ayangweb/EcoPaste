package ui

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type settingsNoticeModel struct {
	err error
}

func (*settingsNoticeModel) Load() presentation.SettingsValues              { return presentation.SettingsValues{} }
func (m *settingsNoticeModel) Apply(string, any) error                      { return m.err }
func (*settingsNoticeModel) SuspendShortcuts(bool)                          {}
func (*settingsNoticeModel) RequestPermission(core.Permission, func(error)) {}

func TestSettingsFailureRestoresControlsAndPreservesRepeatedNotices(t *testing.T) {
	posts := make(chan func(), 8)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(cx.Dispose)
	model := &settingsNoticeModel{err: errors.New("shortcut is already in use")}
	tree := core.NewTree(cx, core.ApproxTextEngine{})
	var native core.Native
	window := SettingsWindow(model)
	tree.Mount(func(scope *core.Scope) core.Node {
		root := window(scope).(core.View)
		native = root.Children[1].(core.Native)
		return root
	})
	tree.Commit()
	if _, exists := native.PropsFunc()["error"]; exists {
		t.Fatal("settings still renders a separate error prop")
	}
	for range 2 {
		native.OnEvent("change", presentation.SettingsChange{Path: "shortcuts.openClipboard", Value: "alt+c"})
		runHistoryPost(t, posts)
		batch := tree.Commit()
		if batch == nil {
			t.Fatal("failed settings change emitted no native commands")
		}
		commands := []string{}
		var notices []macos.Notice
		for _, item := range batch.Items {
			commands = append(commands, item.Value)
			if item.Value == "notice" {
				notices = append(notices, item.Data.(macos.Notice))
			}
		}
		if !slices.Contains(commands, "settingsRejected") || !slices.Contains(commands, "shortcutRejected") {
			t.Fatalf("failed settings change did not restore native controls: %v", commands)
		}
		if len(notices) != 1 || notices[0].Kind != macos.NoticeError || notices[0].Message != model.err.Error() ||
			notices[0].Title != i18n.T(i18n.NoticeSettingsFailed) {
			t.Fatalf("settings notices = %+v", notices)
		}
	}
}

func TestSettingsFailureTitlesDescribeTheFailedAction(t *testing.T) {
	for path, want := range map[string]i18n.Key{
		"settings.reset":          i18n.NoticeSettingsResetFailed,
		"general.dataDir":         i18n.NoticeDataDirMoveFailed,
		"general.defaultDataDir":  i18n.NoticeDataDirRestoreFailed,
		"backup.export":           i18n.BackupExportFailed,
		"backup.import":           i18n.BackupImportFailed,
		"update.check":            i18n.UpdateCheckFailedTitle,
		"logs.open":               i18n.OpenLogsFailed,
		"shortcuts.openClipboard": i18n.NoticeSettingsFailed,
	} {
		if got := settingsFailureTitle(path); got != want {
			t.Errorf("settings failure title for %q = %q, want %q", path, got, want)
		}
	}
}

func TestSettingsCanceledChangeShowsNoError(t *testing.T) {
	posts := make(chan func(), 8)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(cx.Dispose)
	tree := core.NewTree(cx, core.ApproxTextEngine{})
	var native core.Native
	window := SettingsWindow(&settingsNoticeModel{err: context.Canceled})
	tree.Mount(func(scope *core.Scope) core.Node {
		root := window(scope).(core.View)
		native = root.Children[1].(core.Native)
		return root
	})
	tree.Commit()
	native.OnEvent("change", presentation.SettingsChange{Path: "general.autoStart", Value: true})
	runHistoryPost(t, posts)
	batch := tree.Commit()
	if batch == nil {
		return
	}
	for _, item := range batch.Items {
		if item.Value == "notice" {
			t.Fatalf("canceled setting displayed notice: %+v", item.Data)
		}
	}
}
