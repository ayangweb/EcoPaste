//go:build darwin

package app

// LegacyLoginLaunchData marks a launch from the 1.x LaunchAgent as login data
// so a duplicate sign-in launch stays silent instead of dispatching Reopen.
// The modern SMAppService login item starts the app once without arguments.
func LegacyLoginLaunchData(args []string) ([]byte, error) {
	for _, arg := range args {
		if arg == legacyAutoLaunchArg || arg == "-auto-launch" {
			return []byte(loginLaunchPayload), nil
		}
	}
	return nil, nil
}

const (
	legacyAutoLaunchArg = "--auto-launch"
	loginLaunchPayload  = "login"
)
