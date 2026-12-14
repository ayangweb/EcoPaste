package sourceapp

import (
	"runtime"
	"testing"
)

func TestDefaultsFollowPlatform(t *testing.T) {
	defaults := Defaults()
	if runtime.GOOS != "darwin" {
		if len(defaults) != 0 {
			t.Fatalf("defaults = %+v, want none", defaults)
		}
		return
	}
	if len(defaults) != 2 {
		t.Fatalf("defaults = %+v", defaults)
	}
	for _, permission := range defaults {
		if permission.Mode != ModeBlockCapture || permission.Origin != OriginSystem {
			t.Errorf("default = %+v", permission)
		}
	}
}

func TestPolicyBlocksCaptureAndWake(t *testing.T) {
	policy := NewPolicy()
	policy.Replace([]Permission{
		{AppID: "capture", Mode: ModeBlockCapture, Origin: OriginUser},
		{AppID: "wake", Mode: ModeBlockWake, Origin: OriginUser},
		{AppID: "both", Mode: ModeBlockCaptureAndWake, Origin: OriginUser},
		{AppID: "wakePlain", Mode: ModeBlockWake | ModeCopyPlain, Origin: OriginUser},
		{AppID: "allowed", Mode: ModeAllowed, Origin: OriginUser},
		{AppID: "copyPlain", Mode: ModeCopyPlain, Origin: OriginUser},
		{AppID: "pastePlain", Mode: ModePastePlain, Origin: OriginUser},
	})
	cases := []struct {
		id            string
		blocksCapture bool
		blocksWake    bool
		copyPlain     bool
		pastePlain    bool
	}{
		{"capture", true, false, false, false},
		{"wake", false, true, false, false},
		{"both", true, true, false, false},
		{"wakePlain", false, true, true, false},
		{"allowed", false, false, false, false},
		{"copyPlain", false, false, true, false},
		{"pastePlain", false, false, false, true},
		{"unknown", false, false, false, false},
		{"", false, false, false, false},
	}
	for _, tc := range cases {
		if got := policy.BlocksCapture(tc.id); got != tc.blocksCapture {
			t.Errorf("%s blocks capture = %v", tc.id, got)
		}
		if got := policy.BlocksWake(tc.id); got != tc.blocksWake {
			t.Errorf("%s blocks wake = %v", tc.id, got)
		}
		if got := policy.CopyPlain(tc.id); got != tc.copyPlain {
			t.Errorf("%s copy plain = %v", tc.id, got)
		}
		if got := policy.PastePlain(tc.id); got != tc.pastePlain {
			t.Errorf("%s paste plain = %v", tc.id, got)
		}
	}
}

func TestPolicyKeepsAllowedUserRecord(t *testing.T) {
	policy := NewPolicy()
	policy.Apply(Permission{AppID: "com.apple.Passwords", Mode: ModeAllowed, Origin: OriginSystem})
	permission, ok := policy.PermissionFor("com.apple.Passwords")
	if !ok || permission.Mode != ModeAllowed || permission.Origin != OriginSystem {
		t.Fatalf("permission = %+v, ok = %v", permission, ok)
	}
	if policy.BlocksCapture("com.apple.Passwords") {
		t.Error("allowed user record still blocks capture")
	}
	policy.Apply(Permission{AppID: "com.apple.Passwords", Mode: ModeAllowed, Origin: OriginUser})
	permission, _ = policy.PermissionFor("com.apple.Passwords")
	if permission.Origin != OriginUser {
		t.Fatalf("origin = %q, want user", permission.Origin)
	}
}

func TestModeTextRoundTripsAndRejectsUnknownValues(t *testing.T) {
	modes := []Mode{
		ModeAllowed,
		ModeBlockCapture,
		ModeBlockWake,
		ModeBlockCaptureAndWake,
		ModeCopyPlain,
		ModePastePlain,
		ModeSkipSensitive,
		ModeBlockCapture | ModeCopyPlain,
		ModeCopyPlain | ModePastePlain | ModeSkipSensitive,
	}
	for _, mode := range modes {
		text := mode.String()
		parsed, ok := ParseMode(text)
		if !ok || parsed != mode {
			t.Errorf("mode %v wrote %q and parsed as %v (ok = %v)", mode, text, parsed, ok)
		}
	}
	for _, value := range []string{"", "silent", "blockCapture+", "+blockWake", "allowed+blockWake"} {
		if _, ok := ParseMode(value); ok {
			t.Errorf("ParseMode(%q) accepted an unknown mode", value)
		}
	}
}

func TestIsModeAcceptsCombinationsAndRejectsUnknownBits(t *testing.T) {
	for _, mode := range []Mode{
		ModeAllowed,
		ModeBlockCaptureAndWake,
		ModeBlockWake | ModeCopyPlain | ModePastePlain,
		ModeBlockCapture | ModeBlockWake | ModeCopyPlain | ModePastePlain | ModeSkipSensitive,
	} {
		if !IsMode(mode) {
			t.Errorf("IsMode(%v) = false", mode)
		}
	}
	for _, mode := range []Mode{1 << 5, 1 << 6, ModeBlockCapture | 1<<7} {
		if IsMode(mode) {
			t.Errorf("IsMode(%v) = true", mode)
		}
	}
}
