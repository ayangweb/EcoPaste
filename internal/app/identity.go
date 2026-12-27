package app

import (
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// developmentIdentityError prevents a development build from claiming the
// release identity, which would share LaunchServices state and settings with
// an installed EcoPaste build.
func developmentIdentityError(info core.AppInfo) error {
	return storage.ValidateDevelopmentIdentity(info)
}
