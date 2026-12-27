//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"testing"
)

const legacyLaunchAgentFixture = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>EcoPaste</string>
	<key>ProgramArguments</key>
	<array>
		<string>/Applications/EcoPaste.app/Contents/MacOS/EcoPaste</string>
		<string>--auto-launch</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`

func TestLegacyLoginAgentMatchesOnlyEcoPasteAutoLaunch(t *testing.T) {
	if !legacyLoginAgentBelongsToEcoPaste([]byte(legacyLaunchAgentFixture)) {
		t.Fatal("1.x EcoPaste LaunchAgent fixture was not recognized")
	}
	otherLabel := []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>Label</key><string>Other</string><key>ProgramArguments</key><array><string>/tmp/Other</string><string>--auto-launch</string></array></dict></plist>`)
	if legacyLoginAgentBelongsToEcoPaste(otherLabel) {
		t.Fatal("LaunchAgent with another label must not match")
	}
	noAutoLaunch := []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>Label</key><string>EcoPaste</string><key>ProgramArguments</key><array><string>/Applications/EcoPaste.app/Contents/MacOS/EcoPaste</string></array></dict></plist>`)
	if legacyLoginAgentBelongsToEcoPaste(noAutoLaunch) {
		t.Fatal("LaunchAgent without --auto-launch must not match")
	}
	if legacyLoginAgentBelongsToEcoPaste([]byte("not a plist")) {
		t.Fatal("malformed plist must not match")
	}
}

func TestRemoveLegacyLoginAgentFromHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, legacyLoginAgentFile)
	if err := os.WriteFile(path, []byte(legacyLaunchAgentFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveLegacyLoginAgent()
	if err != nil || !removed {
		t.Fatalf("RemoveLegacyLoginAgent = %v, %v; want true, nil", removed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("legacy LaunchAgent still exists: %v", err)
	}
	removed, err = RemoveLegacyLoginAgent()
	if err != nil || removed {
		t.Fatalf("second RemoveLegacyLoginAgent = %v, %v; want false, nil", removed, err)
	}
}

func TestRemoveLegacyLoginAgentLeavesOtherPlist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, legacyLoginAgentFile)
	other := []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>Label</key><string>Other</string><key>ProgramArguments</key><array><string>/tmp/Other</string><string>--auto-launch</string></array></dict></plist>`)
	if err := os.WriteFile(path, other, 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveLegacyLoginAgent()
	if err != nil || removed {
		t.Fatalf("RemoveLegacyLoginAgent = %v, %v; want false, nil", removed, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("unrelated LaunchAgent was removed: %v", err)
	}
}
