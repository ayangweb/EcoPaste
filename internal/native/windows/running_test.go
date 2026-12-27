//go:build windows

package windows

import (
	"strings"
	"testing"
)

func TestRunningAppsAreUniqueAndSorted(t *testing.T) {
	first := RunningApps()
	second := RunningApps()
	for _, apps := range [][]AppInfo{first, second} {
		seen := make(map[string]bool, len(apps))
		for i, app := range apps {
			if app.ID == "" || app.Name == "" {
				t.Fatalf("incomplete app info: %+v", app)
			}
			key := strings.ToLower(app.ID)
			if seen[key] {
				t.Fatalf("duplicate app %q", app.ID)
			}
			seen[key] = true
			if i == 0 {
				continue
			}
			prev := apps[i-1]
			left := strings.ToLower(prev.Name)
			right := strings.ToLower(app.Name)
			if left > right || left == right && strings.ToLower(prev.ID) > key {
				t.Fatalf("apps out of order: %+v before %+v", prev, app)
			}
		}
	}
}
