package storage

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
)

// ValidateDevelopmentIdentity prevents a development build from claiming the
// release identity, which would share persistent state and instance
// ownership with an installed EcoPaste build.
func ValidateDevelopmentIdentity(info core.AppInfo) error {
	if info.Development && info.ID != "" && info.ID != DevelopmentBundleID {
		return fmt.Errorf("development build uses bundle id %q; build with -id %s", info.ID, DevelopmentBundleID)
	}
	return nil
}
