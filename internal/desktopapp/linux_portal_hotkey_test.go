//go:build linux

package desktopapp

import (
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/nsgo-dev/nsgo/desktop"
)

func TestLinuxPortalTrigger(t *testing.T) {
	tests := []struct {
		value string
		want  string
		ok    bool
	}{
		{value: "Alt+C", want: "ALT+c", ok: true},
		{value: "Control+Shift+K", want: "CTRL+SHIFT+k", ok: true},
		{value: "Command+Alt+C", want: "ALT+LOGO+c", ok: true},
		{value: "Alt+ArrowUp", want: "ALT+Up", ok: true},
		{value: "Alt+Esc", want: "ALT+Escape", ok: true},
		{value: "Alt++", want: "ALT+plus", ok: true},
		{value: "Alt+;", want: "ALT+semicolon", ok: true},
		{value: "F5", want: "F5", ok: true},
		{value: "Alt+F12", want: "ALT+F12", ok: true},
		{value: "", ok: false},
		{value: "Alt+Unknown", ok: false},
	}
	for _, test := range tests {
		got, ok := linuxPortalTrigger(test.value)
		if ok != test.ok || got != test.want {
			t.Errorf("linuxPortalTrigger(%q) = %q, %v; want %q, %v", test.value, got, ok, test.want, test.ok)
		}
	}
}

func TestPortalShortcutIDIsStablePerActionAndTrigger(t *testing.T) {
	first := portalShortcutID("openClipboard", "ALT+c")
	if first != "openClipboard-ALT-c" {
		t.Fatalf("shortcut ID = %q, want openClipboard-ALT-c", first)
	}
	if again := portalShortcutID("openClipboard", "ALT+c"); again != first {
		t.Fatalf("shortcut ID changed across calls: %q != %q", again, first)
	}
	if changed := portalShortcutID("openClipboard", "ALT+d"); changed == first {
		t.Fatalf("changed trigger kept shortcut ID %q", changed)
	}
	if other := portalShortcutID("openPreference", "ALT+c"); other == first {
		t.Fatalf("different actions share shortcut ID %q", other)
	}
}

func TestPortalBoundShortcutIDs(t *testing.T) {
	results := map[string]dbus.Variant{
		"shortcuts": dbus.MakeVariant([]interface{}{
			[]interface{}{"openClipboard-ALT-c", map[string]dbus.Variant{}},
			[]interface{}{"openPreference-ALT-x", map[string]dbus.Variant{}},
		}),
	}
	ids := portalBoundShortcutIDs(results)
	if !ids["openClipboard-ALT-c"] || !ids["openPreference-ALT-x"] || len(ids) != 2 {
		t.Fatalf("bound IDs = %v", ids)
	}
	if ids := portalBoundShortcutIDs(nil); len(ids) != 0 {
		t.Fatalf("nil results bound IDs = %v", ids)
	}
}

func TestPortalBoundShortcutIDsSkipsUnboundTriggerDescriptions(t *testing.T) {
	results := map[string]dbus.Variant{
		"shortcuts": dbus.MakeVariant([]interface{}{
			[]interface{}{"openClipboard-ALT-c", map[string]dbus.Variant{"trigger_description": dbus.MakeVariant("Alt+C")}},
			[]interface{}{"openPreference-ALT-x", map[string]dbus.Variant{"trigger_description": dbus.MakeVariant("")}},
			[]interface{}{"openPreference-ALT-d", map[string]dbus.Variant{"trigger_description": dbus.MakeVariant(dbus.MakeVariant("Alt+D"))}},
			[]interface{}{"legacyShortcut", map[string]dbus.Variant{}},
		}),
	}
	ids := portalBoundShortcutIDs(results)
	if !ids["openClipboard-ALT-c"] || !ids["openPreference-ALT-d"] || !ids["legacyShortcut"] {
		t.Fatalf("bound IDs = %v", ids)
	}
	if ids["openPreference-ALT-x"] || len(ids) != 3 {
		t.Fatalf("unbound shortcut was reported as bound: %v", ids)
	}
	unbound := portalUnboundShortcutIDs(results)
	if !unbound["openPreference-ALT-x"] || len(unbound) != 1 {
		t.Fatalf("unbound IDs = %v", unbound)
	}
}

func TestPortalApplyBoundTreatsUnboundAsUnsupported(t *testing.T) {
	reg := &portalHotKeyRegistration{
		entries: []portalHotKeyEntry{
			{binding: portalHotKeyBinding{ID: "bound"}, handle: &portalHotKeyHandle{state: desktop.HotKeyPending}},
			{binding: portalHotKeyBinding{ID: "unbound"}, handle: &portalHotKeyHandle{state: desktop.HotKeyPending}},
			{binding: portalHotKeyBinding{ID: "missing"}, handle: &portalHotKeyHandle{state: desktop.HotKeyPending}},
		},
	}
	reg.applyBound(map[string]bool{"bound": true}, map[string]bool{"unbound": true})
	want := []desktop.HotKeyState{desktop.HotKeyRegistered, desktop.HotKeyUnsupported, desktop.HotKeyTaken}
	for i, entry := range reg.entries {
		if got := entry.handle.State(); got != want[i] {
			t.Fatalf("entry %d state = %v, want %v", i, got, want[i])
		}
	}
}

func TestPortalVariantString(t *testing.T) {
	if got := portalVariantString(dbus.MakeVariant("value")); got != "value" {
		t.Fatalf("string variant = %q", got)
	}
	if got := portalVariantString(dbus.MakeVariant(dbus.ObjectPath("/session"))); got != "/session" {
		t.Fatalf("object path variant = %q", got)
	}
	if got := portalVariantString(dbus.MakeVariant(dbus.MakeVariant("nested"))); got != "nested" {
		t.Fatalf("nested variant = %q", got)
	}
}

func TestPortalActivatedToken(t *testing.T) {
	body := []any{
		dbus.ObjectPath("/org/freedesktop/portal/desktop/session/1_1/eco"),
		"openClipboard",
		uint64(1234),
		map[string]dbus.Variant{"activation_token": dbus.MakeVariant("gnome-shell//token")},
	}
	if got := portalActivatedToken(body); got != "gnome-shell//token" {
		t.Fatalf("variant map token = %q", got)
	}
	body[3] = map[string]any{"activation_token": dbus.MakeVariant("kde//token")}
	if got := portalActivatedToken(body); got != "kde//token" {
		t.Fatalf("any map variant token = %q", got)
	}
	body[3] = map[string]any{"activation_token": "plain-token"}
	if got := portalActivatedToken(body); got != "plain-token" {
		t.Fatalf("any map string token = %q", got)
	}
	body[3] = map[string]any{}
	if got := portalActivatedToken(body); got != "" {
		t.Fatalf("missing token = %q", got)
	}
	if got := portalActivatedToken(body[:3]); got != "" {
		t.Fatalf("short body token = %q", got)
	}
}
