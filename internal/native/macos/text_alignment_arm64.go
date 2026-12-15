//go:build darwin && arm64

package macos

// AppKit numbers NSTextAlignment differently per CPU architecture:
// TARGET_ABI_USES_IOS_VALUES in TargetConditionals.h is true whenever the
// target is not x86_64, so Apple silicon follows the UIKit values while
// Intel Macs keep the legacy AppKit numbering. Calling setAlignment: with a
// raw integer would flip center and right between the two builds, so only
// these named constants may be passed to AppKit.
const (
	textAlignmentCenter int64 = 1
	textAlignmentRight  int64 = 2
)
