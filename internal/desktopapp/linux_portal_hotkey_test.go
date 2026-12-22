//go:build linux

package desktopapp

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

func TestPortalRegistrationWithoutSpecsClearsStaleSessions(t *testing.T) {
	client := newPortalHotKeysClient()
	stale := dbus.ObjectPath("/org/freedesktop/portal/desktop/session/1_1/stale")
	client.gen = 1
	client.sessions[1] = stale
	client.activations[stale] = map[string]portalActivation{"openClipboard": {}}
	notified := false
	reg := client.newRegistration(nil, []portalHotKeyBinding{{Action: "openClipboard", Trigger: ""}}, nil)
	reg.onChange = func() { notified = true }
	client.run(reg)
	if !notified {
		t.Fatal("registration without specs did not notify")
	}
	if len(client.sessions) != 0 || len(client.activations) != 0 {
		t.Fatalf("stale portal state remains: sessions=%v activations=%v", client.sessions, client.activations)
	}
}

func TestPortalDiscardSessionLockedRemovesOnlyTarget(t *testing.T) {
	client := newPortalHotKeysClient()
	keep := dbus.ObjectPath("/session/keep")
	drop := dbus.ObjectPath("/session/drop")
	client.sessions[1] = keep
	client.sessions[2] = drop
	client.activations[keep] = map[string]portalActivation{"openPreference": {}}
	client.activations[drop] = map[string]portalActivation{"openClipboard": {}}
	client.discardSessionLocked(nil, 2, drop)
	if client.sessions[1] != keep || len(client.activations[keep]) != 1 {
		t.Fatalf("unrelated session was discarded: sessions=%v activations=%v", client.sessions, client.activations)
	}
	if _, ok := client.sessions[2]; ok {
		t.Fatalf("discarded session still mapped: %v", client.sessions)
	}
	if _, ok := client.activations[drop]; ok {
		t.Fatalf("discarded session activation remains: %v", client.activations)
	}
}

func TestPortalEnsureConnRetriesAfterInitialFailure(t *testing.T) {
	dir := t.TempDir()
	socket := filepath.Join(dir, "bus")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(dir, "missing"))
	client := newPortalHotKeysClient()
	if _, err := client.ensureConnLocked(); err == nil {
		t.Fatal("connect to missing bus unexpectedly succeeded")
	}
	if client.conn != nil {
		t.Fatal("failed connection was cached")
	}
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is not installed")
	}
	out, err := exec.Command(daemon, "--session", "--address=unix:path="+socket, "--fork", "--print-address=1", "--print-pid=1").Output()
	if err != nil {
		t.Skipf("start private dbus-daemon: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		t.Fatalf("unexpected dbus-daemon output: %q", out)
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(lines[1])); err == nil && pid > 0 {
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGTERM) })
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+socket)
	conn, err := client.ensureConnLocked()
	if err != nil {
		t.Fatalf("connection was not retried after initial failure: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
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
