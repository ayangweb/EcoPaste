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

func TestModeCombinations(t *testing.T) {
	valid := 0
	for mode := Mode(0); mode <= allModeFlags; mode++ {
		conflict := mode.Has(ModeBlockCapture) && (mode.Has(ModeCopyPlain) || mode.Has(ModeSkipSensitive))
		parsed, ok := ParseMode(mode.String())
		if IsMode(mode) == conflict || ok == conflict || ok && parsed != mode {
			t.Errorf("mode %05b: conflict=%v parsed=%05b ok=%v", mode, conflict, parsed, ok)
		}
		if conflict {
			continue
		}
		valid++
		for _, flag := range modeFlags {
			for _, enable := range []bool{false, true} {
				next := mode.WithRule(flag.mode, enable)
				if !IsMode(next) {
					t.Errorf("mode %05b setting %s to %t yielded %05b", mode, flag.name, enable, next)
				}
			}
		}
	}
	if valid != 20 {
		t.Errorf("valid selections = %d, want 20", valid)
	}
	for _, value := range []string{"", "silent", "blockCapture+", "+blockWake", "allowed+blockWake", "copyPlain+copyPlain", "pastePlain+copyPlain", "blockCapture+blockWake"} {
		if _, ok := ParseMode(value); ok {
			t.Errorf("ParseMode(%q) accepted an invalid value", value)
		}
	}
	for _, mode := range []Mode{1 << 5, 1 << 6, ModeBlockCapture | 1<<7} {
		if IsMode(mode) {
			t.Errorf("IsMode(%08b) = true", mode)
		}
	}
}

func TestModeBlockCaptureHasPriority(t *testing.T) {
	independent := ModeBlockWake | ModePastePlain
	mode := independent | ModeCopyPlain | ModeSkipSensitive
	blocked := mode.WithRule(ModeBlockCapture, true)
	if blocked != independent|ModeBlockCapture {
		t.Fatalf("blocked mode = %v", blocked)
	}
	for _, rule := range []Mode{ModeCopyPlain, ModeSkipSensitive} {
		if !blocked.DisabledRules().Has(rule) || blocked.WithRule(rule, true) != blocked {
			t.Errorf("rule %v could override blocked capture", rule)
		}
	}
	if got := blocked.WithRule(ModeBlockCapture, false); got != independent || got.DisabledRules() != 0 {
		t.Errorf("unblocked mode = %v", got)
	}
	policy := NewPolicy()
	permission := Permission{AppID: "app", Mode: mode | ModeBlockCapture, Origin: OriginUser}
	policy.Replace([]Permission{permission})
	if policy.ModeFor("app") != blocked {
		t.Error("loading redundant capture rules weakened the policy")
	}
	permission.AppID = "second"
	policy.Apply(permission)
	if policy.ModeFor("second") != blocked {
		t.Error("applying redundant capture rules weakened the policy")
	}
}
