package app

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
)

func TestTrayMenuKeepsOnlyDailyAndVersionActions(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	i18n.SetLanguage("zh-CN")

	menu := trayMenu{shortcuts: func() (string, string) { return "alt+c", "alt+x" }}
	items := menu.items()
	want := []struct {
		label     string
		separator bool
	}{
		{label: "打开剪贴板"},
		{label: "暂停记录"},
		{label: "设置…"},
		{separator: true},
		{label: "检查更新…"},
		{label: i18n.Tf(i18n.TrayVersion, core.App().Version)},
		{label: "重新启动"},
		{separator: true},
		{label: "退出"},
	}
	if len(items) != len(want) {
		t.Fatalf("tray items = %d, want %d", len(items), len(want))
	}
	for index, expected := range want {
		item := items[index]
		if item.Separator != expected.separator || item.Label != expected.label {
			t.Fatalf("item %d = %+v, want label %q separator %v", index, item, expected.label, expected.separator)
		}
	}
	if !items[1].Disabled {
		t.Fatal("pause item stays enabled without a clipboard runtime")
	}
	if !items[5].Disabled {
		t.Fatal("version item must stay disabled")
	}
	if items[4].OnSelect == nil || items[6].OnSelect == nil {
		t.Fatal("update and restart items need actions")
	}

	i18n.SetLanguage("en-US")
	if label := menu.items()[0].Label; label != "Open Clipboard" {
		t.Fatalf("en-US open clipboard label = %q", label)
	}
}
