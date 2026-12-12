//go:build darwin

package macos

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ebitengine/purego/objc"
)

// RunningApps lists running regular applications, deduplicated by bundle id.
func RunningApps() []sourceapp.AppInfo {
	var apps []sourceapp.AppInfo
	onMain(func() {
		workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
		running := send[objc.ID](workspace, sel("runningApplications"))
		if running == 0 {
			return
		}
		count := send[uint](running, sel("count"))
		seen := make(map[string]struct{}, count)
		for i := uint(0); i < count; i++ {
			app := send[objc.ID](running, sel("objectAtIndex:"), i)
			if app == 0 || send[int64](app, sel("activationPolicy")) != activationPolicyRegular {
				continue
			}
			bundleID := goString(send[objc.ID](app, sel("bundleIdentifier")))
			if bundleID == "" {
				continue
			}
			if _, ok := seen[bundleID]; ok {
				continue
			}
			seen[bundleID] = struct{}{}
			name := goString(send[objc.ID](app, sel("localizedName")))
			if name == "" {
				name = bundleID
			}
			path := ""
			if url := send[objc.ID](app, sel("bundleURL")); url != 0 {
				path = goString(send[objc.ID](url, sel("path")))
			}
			apps = append(apps, sourceapp.AppInfo{BundleID: bundleID, Name: name, Path: path})
		}
	})
	return apps
}

// AppPathForBundleID returns the installed application bundle path for a
// bundle identifier, including applications that are not currently running.
func AppPathForBundleID(bundleID string) string {
	if bundleID == "" {
		return ""
	}
	var path string
	onMain(func() {
		workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
		url := workspace.Send(sel("URLForApplicationWithBundleIdentifier:"), nsString(bundleID))
		if url != 0 {
			path = goString(url.Send(sel("path")))
		}
	})
	return path
}

// ResolveApp reads a .app bundle's identity and display name.
func ResolveApp(path string) (sourceapp.AppInfo, error) {
	if filepath.Ext(path) != ".app" {
		return sourceapp.AppInfo{}, i18n.Error(i18n.ErrorSelectBundle)
	}
	info, err := os.Stat(path)
	if err != nil {
		return sourceapp.AppInfo{}, fmt.Errorf(i18n.T(i18n.ErrorAppMissing), err)
	}
	if !info.IsDir() {
		return sourceapp.AppInfo{}, i18n.Error(i18n.ErrorAppPackage)
	}

	result := sourceapp.AppInfo{Path: path}
	onMain(func() {
		bundle := send[objc.ID](objc.ID(class("NSBundle")), sel("bundleWithPath:"), nsString(path))
		if bundle == 0 {
			return
		}
		result.BundleID = bundleString(bundle, sel("infoDictionary"), "CFBundleIdentifier")
		result.Name = localizedBundleName(path)
		if result.Name == "" {
			result.Name = bundleDisplayName(bundle)
		}
	})
	if result.BundleID == "" {
		return sourceapp.AppInfo{}, i18n.Error(i18n.ErrorAppIdentifier)
	}
	if result.Name == "" {
		result.Name = filepath.Base(path[:len(path)-len(".app")])
	}
	return result, nil
}

// localizedBundleName asks LaunchServices for the user-facing application name,
// which includes the system language for apps that are not running. It is
// empty when metadata is unavailable, so callers fall back to Info.plist.
func localizedBundleName(path string) string {
	url := objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString(path))
	item := objc.ID(class("NSMetadataItem")).Send(sel("alloc")).Send(sel("initWithURL:"), url)
	if item == 0 {
		return ""
	}
	defer item.Send(sel("release"))
	name := goString(item.Send(sel("valueForAttribute:"), nsString("kMDItemDisplayName")))
	return strings.TrimSuffix(name, ".app")
}

func bundleDisplayName(bundle objc.ID) string {
	for _, dictionary := range []objc.SEL{sel("localizedInfoDictionary"), sel("infoDictionary")} {
		for _, key := range []string{"CFBundleDisplayName", "CFBundleName"} {
			if name := bundleString(bundle, dictionary, key); name != "" {
				return name
			}
		}
	}
	return ""
}

func bundleString(bundle objc.ID, dictionary objc.SEL, key string) string {
	info := send[objc.ID](bundle, dictionary)
	if info == 0 {
		return ""
	}
	return goString(send[objc.ID](info, sel("objectForKey:"), nsString(key)))
}
