//go:build darwin

package app

import "testing"

func TestLegacyLoginLaunchData(t *testing.T) {
	payload, err := LegacyLoginLaunchData([]string{"--auto-launch"})
	if err != nil || string(payload) != loginLaunchPayload {
		t.Fatalf("legacy login payload = %q, %v; want %q, nil", payload, err, loginLaunchPayload)
	}
	payload, err = LegacyLoginLaunchData([]string{"--", "--auto-launch"})
	if err != nil || string(payload) != loginLaunchPayload {
		t.Fatalf("legacy login payload after -- = %q, %v; want %q, nil", payload, err, loginLaunchPayload)
	}
	payload, err = LegacyLoginLaunchData(nil)
	if err != nil || payload != nil {
		t.Fatalf("ordinary launch payload = %q, %v; want nil, nil", payload, err)
	}
}
