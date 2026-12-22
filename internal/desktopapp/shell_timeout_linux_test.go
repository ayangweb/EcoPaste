//go:build linux

package desktopapp

import (
	"testing"
	"time"
)

func TestLinuxHotKeyRegistrationTimeout(t *testing.T) {
	envWith := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	tests := []struct {
		name          string
		displayServer string
		env           map[string]string
		want          time.Duration
	}{
		{name: "native wayland backend", displayServer: "wayland", want: waylandHotKeyRegistrationTimeout},
		{name: "wayland display", env: map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, want: waylandHotKeyRegistrationTimeout},
		{name: "wayland session type", env: map[string]string{"XDG_SESSION_TYPE": "wayland"}, want: waylandHotKeyRegistrationTimeout},
		{name: "wayland gdk backend", env: map[string]string{"GDK_BACKEND": "wayland,x11"}, want: waylandHotKeyRegistrationTimeout},
		{name: "native x11", displayServer: "x11", want: 0},
		{name: "x11 with blank wayland values", displayServer: "x11", env: map[string]string{"WAYLAND_DISPLAY": " ", "XDG_SESSION_TYPE": "", "GDK_BACKEND": "x11"}, want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := linuxHotKeyRegistrationTimeout(test.displayServer, envWith(test.env)); got != test.want {
				t.Fatalf("linuxHotKeyRegistrationTimeout(%q, env) = %v, want %v", test.displayServer, got, test.want)
			}
		})
	}
}

func TestShellHotKeyTimeoutFallsBackToDefault(t *testing.T) {
	shell := &shell{}
	if got := shell.hotKeyTimeout(); got != defaultHotKeyRegistrationTimeout {
		t.Fatalf("hotKeyTimeout without app = %v, want %v", got, defaultHotKeyRegistrationTimeout)
	}
}
