//go:build darwin

package keystroke

import (
	"context"
	"errors"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego"
)

// ErrPermission means macOS has not allowed EcoPaste to post keyboard
// events.
type permissionError struct{}

func (permissionError) Error() string { return i18n.T(i18n.ErrorPastePermission) }

var ErrPermission error = permissionError{}

const (
	keyV             = 0x09
	eventFlagCommand = 1 << 20
	eventTapHID      = 0

	eventSourceStateCombinedSession = 0
	modifierShift                   = 1 << 17
	modifierControl                 = 1 << 18
	modifierOption                  = 1 << 19
	modifierCommand                 = 1 << 20
	modifierPollInterval            = 10 * time.Millisecond
	modifierReleaseTimeout          = 600 * time.Millisecond
)

var (
	cgEventCreateKeyboardEvent func(source uintptr, key uint16, down bool) uintptr
	cgEventSetFlags            func(event uintptr, flags uint64)
	cgEventPost                func(tap uint32, event uintptr)
	cgEventSourceFlagsState    func(state uint32) uint64
	cfRelease                  func(value uintptr)
)

func init() {
	coreGraphics, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&cgEventCreateKeyboardEvent, coreGraphics, "CGEventCreateKeyboardEvent")
	purego.RegisterLibFunc(&cgEventSetFlags, coreGraphics, "CGEventSetFlags")
	purego.RegisterLibFunc(&cgEventPost, coreGraphics, "CGEventPost")
	purego.RegisterLibFunc(&cgEventSourceFlagsState, coreGraphics, "CGEventSourceFlagsState")

	coreFoundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&cfRelease, coreFoundation, "CFRelease")
}

// ModifierKeysPressed reports whether Command, Option, Control or Shift is
// currently held, so a global shortcut can wait for its own modifiers to be
// released before injecting a paste keystroke.
func ModifierKeysPressed() bool {
	flags := cgEventSourceFlagsState(eventSourceStateCombinedSession)
	return flags&(modifierShift|modifierControl|modifierOption|modifierCommand) != 0
}

// WaitForModifiersReleased waits until no common shortcut modifier is held,
// with a bounded wait so a stuck key state cannot block the paste forever.
func WaitForModifiersReleased(ctx context.Context) error {
	deadline := time.NewTimer(modifierReleaseTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(modifierPollInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ModifierKeysPressed() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return nil
		case <-ticker.C:
		}
	}
}

// SendPaste posts Command-V to the frontmost application. The caller must check
// accessibility immediately before posting input events.
func SendPaste() error {
	source := uintptr(0)
	down := cgEventCreateKeyboardEvent(source, keyV, true)
	if down == 0 {
		return errors.New(i18n.T(i18n.ErrorPasteEvent))
	}
	defer cfRelease(down)
	up := cgEventCreateKeyboardEvent(source, keyV, false)
	if up == 0 {
		return errors.New(i18n.T(i18n.ErrorPasteRelease))
	}
	defer cfRelease(up)
	cgEventSetFlags(down, eventFlagCommand)
	cgEventSetFlags(up, eventFlagCommand)
	cgEventPost(eventTapHID, down)
	cgEventPost(eventTapHID, up)
	return nil
}
