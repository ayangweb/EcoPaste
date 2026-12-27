//go:build windows || linux

package desktopapp

import (
	"os"
	"slices"
	"testing"
)

func TestLoginLaunchArgumentIsVisibleToNSGo(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })

	os.Args = []string{"EcoPaste.exe"}
	login := &runner{loginLaunch: true}
	login.restoreLoginLaunchArgument()
	if len(os.Args) != 2 || os.Args[1] != loginLaunchArgument {
		t.Fatalf("os.Args after restore = %v, want login launch argument", os.Args)
	}

	os.Args = []string{"EcoPaste.exe", "--auto-launch"}
	legacy := &runner{loginLaunch: true}
	legacy.restoreLoginLaunchArgument()
	if !slices.Equal(os.Args, []string{"EcoPaste.exe", "--auto-launch"}) {
		t.Fatalf("legacy os.Args changed to %v", os.Args)
	}

	os.Args = []string{"EcoPaste.exe"}
	manual := &runner{}
	manual.restoreLoginLaunchArgument()
	if !slices.Equal(os.Args, []string{"EcoPaste.exe"}) {
		t.Fatalf("manual os.Args changed to %v", os.Args)
	}
}

func TestLoginLaunchDataIsOnlyEmittedForLoginLaunch(t *testing.T) {
	payload, err := (&runner{loginLaunch: true}).parseLoginLaunchData([]string{loginLaunchArgument})
	if err != nil || string(payload) != loginLaunchPayload {
		t.Fatalf("login payload = %q, %v; want %q, nil", payload, err, loginLaunchPayload)
	}
	payload, err = (&runner{}).parseLoginLaunchData([]string{loginLaunchArgument})
	if err != nil || payload != nil {
		t.Fatalf("manual payload = %q, %v; want nil, nil", payload, err)
	}
}
