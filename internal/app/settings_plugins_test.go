package app

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func TestFormatPluginCommandResult(t *testing.T) {
	if got := formatPluginCommandResult(pluginapi.CommandResult{Message: "queued"}); got != "queued" {
		t.Fatalf("message result = %q", got)
	}
	if got := formatPluginCommandResult(pluginapi.CommandResult{Data: map[string]any{"status": "paired"}}); !strings.Contains(got, `"status": "paired"`) {
		t.Fatalf("data result = %q", got)
	}
	got := formatPluginCommandResult(pluginapi.CommandResult{Message: "ok", Data: map[string]any{"count": 2.0}})
	if !strings.HasPrefix(got, "ok\n") || !strings.Contains(got, `"count": 2`) {
		t.Fatalf("combined result = %q", got)
	}
}

func TestSettingsApplyPluginAction(t *testing.T) {
	installed := ""
	uninstalled := ""
	model := &settingsModel{
		installPlugin: func(id string) (string, error) {
			installed = id
			return "installed " + id, nil
		},
		uninstallPlugin: func(id string) (string, error) {
			uninstalled = id
			return "uninstalled " + id, nil
		},
	}
	installPath := presentation.PluginActionPath("ocr", "install")
	if err := model.Apply(installPath, nil); err != nil {
		t.Fatal(err)
	}
	if installed != "ocr" || model.PluginCommandResult(installPath) != "installed ocr" {
		t.Fatalf("install action = %q, result %q", installed, model.PluginCommandResult(installPath))
	}
	uninstallPath := presentation.PluginActionPath("wechat-ime", "uninstall")
	if err := model.Apply(uninstallPath, nil); err != nil {
		t.Fatal(err)
	}
	if uninstalled != "wechat-ime" || model.PluginCommandResult(uninstallPath) != "uninstalled wechat-ime" {
		t.Fatalf("uninstall action = %q, result %q", uninstalled, model.PluginCommandResult(uninstallPath))
	}
	if err := model.Apply(presentation.PluginActionPath("ocr", "unknown"), nil); err == nil {
		t.Fatal("unknown plugin action was accepted")
	}
}
