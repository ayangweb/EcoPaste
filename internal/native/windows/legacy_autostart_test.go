//go:build windows

package windows

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestLegacyRunValueMatches(t *testing.T) {
	cases := []struct {
		name     string
		command  string
		execName string
		want     bool
	}{
		{"quoted", `"C:\Program Files\EcoPaste\EcoPaste.exe" --auto-launch`, "EcoPaste.exe", true},
		{"quoted no args", `"D:\Apps\EcoPaste\EcoPaste.exe"`, "EcoPaste.exe", true},
		{"unquoted", `C:\Program Files\EcoPaste\EcoPaste.exe --auto-launch`, "EcoPaste.exe", true},
		{"bare name", `EcoPaste.exe --auto-launch`, "EcoPaste.exe", true},
		{"case insensitive", `"C:\Apps\EcoPaste\ecopaste.EXE" --AUTO-LAUNCH`, "EcoPaste.exe", true},
		{"suffix is not a match", `"C:\Apps\EcoPaste\NotEcoPaste.exe" --auto-launch`, "EcoPaste.exe", false},
		{"different executable", `"C:\Apps\Other\Other.exe" --auto-launch`, "EcoPaste.exe", false},
		{"empty command", ``, "EcoPaste.exe", false},
		{"empty executable", `"C:\Apps\EcoPaste\EcoPaste.exe"`, "", false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := legacyRunValueMatches(test.command, test.execName); got != test.want {
				t.Fatalf("legacyRunValueMatches(%q, %q) = %v, want %v", test.command, test.execName, got, test.want)
			}
		})
	}
}

func TestDeleteLegacyRunValueRemovesOnlyMatchingEntry(t *testing.T) {
	base := fmt.Sprintf(`Software\EcoPasteLegacyTest-%d`, time.Now().UnixNano())
	runPath := base + `\Run`
	approvedParent := base + `\StartupApproved`
	approvedPath := approvedParent + `\Run`
	for _, path := range []string{approvedPath, approvedParent, runPath, base} {
		path := path
		t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, path) })
	}
	runKey, _, err := registry.CreateKey(registry.CURRENT_USER, runPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatalf("create test Run key: %v", err)
	}
	defer runKey.Close()
	approvedKey, _, err := registry.CreateKey(registry.CURRENT_USER, approvedPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatalf("create test StartupApproved key: %v", err)
	}
	defer approvedKey.Close()

	command := `"C:\Program Files\EcoPaste\EcoPaste.exe" --auto-launch`
	if err := runKey.SetStringValue(LegacyRunValueName, command); err != nil {
		t.Fatalf("seed legacy Run value: %v", err)
	}
	if err := approvedKey.SetBinaryValue(LegacyRunValueName, []byte{1, 2, 3, 4}); err != nil {
		t.Fatalf("seed StartupApproved value: %v", err)
	}

	removed, err := deleteLegacyRunValue(registry.CURRENT_USER, runPath, "EcoPaste.exe")
	if err != nil || !removed {
		t.Fatalf("deleteLegacyRunValue = %v, %v; want true, nil", removed, err)
	}
	readRunKey, err := registry.OpenKey(registry.CURRENT_USER, runPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("reopen Run key: %v", err)
	}
	defer readRunKey.Close()
	if _, _, err := readRunKey.GetStringValue(LegacyRunValueName); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("legacy Run value readable after cleanup: %v", err)
	}
	deleteStartupApprovedValue(registry.CURRENT_USER, approvedPath)
	if _, _, err := approvedKey.GetValue(LegacyRunValueName, nil); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("StartupApproved value still present: %v", err)
	}

	// A Run value for another app stays untouched and keeps StartupApproved data.
	if err := runKey.SetStringValue(LegacyRunValueName, `"C:\Apps\Other\Other.exe" --auto-launch`); err != nil {
		t.Fatalf("seed other Run value: %v", err)
	}
	if err := approvedKey.SetBinaryValue(LegacyRunValueName, []byte{5, 6, 7, 8}); err != nil {
		t.Fatalf("seed other StartupApproved value: %v", err)
	}
	removed, err = deleteLegacyRunValue(registry.CURRENT_USER, runPath, "EcoPaste.exe")
	if err != nil || removed {
		t.Fatalf("foreign deleteLegacyRunValue = %v, %v; want false, nil", removed, err)
	}
	if _, _, err := runKey.GetStringValue(LegacyRunValueName); err != nil {
		t.Fatalf("foreign Run value should remain: %v", err)
	}
	if _, _, err := approvedKey.GetValue(LegacyRunValueName, nil); err != nil {
		t.Fatalf("foreign StartupApproved value should remain: %v", err)
	}
}
