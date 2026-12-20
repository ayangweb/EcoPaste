package app

import (
	"strings"
	"testing"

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
