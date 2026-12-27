//go:build windows

package windows

import (
	"os"
	"time"
	"unsafe"
)

var (
	getAsyncKeyStatePanel = user32.NewProc("GetAsyncKeyState")
	whKeyboardLL          = uintptr(13)
	whMouseLL             = uintptr(14)
)

const (
	panelModCtrl uint32 = 1 << iota
	panelModShift
	panelModAlt
	panelModWin
)

const (
	panelSideShiftL uint32 = 1 << iota
	panelSideShiftR
	panelSideCtrlL
	panelSideCtrlR
	panelSideAltL
	panelSideAltR
	panelSideWinL
	panelSideWinR
)

const (
	panelForwardKey  uint8 = 1
	panelForwardChar uint8 = 2
)

const (
	panelCharNone = iota
	panelCharText
	panelCharDead
)

type panelForward struct {
	kind uint8
	alt  bool
}

// panelFocusPoint is the POINT layout expected by WindowFromPoint on 32-bit
// builds; on 64-bit the two coordinates are packed into one register.
type panelFocusPoint struct {
	x int32
	y int32
}

const (
	llkhfExtended = 0x00000001
	llkhfInjected = 0x00000010
	llmhfInjected = 0x00000001

	wmLButtonDown = 0x0201
	wmRButtonDown = 0x0204
	wmMButtonDown = 0x0207
)

type kbdLLHookStruct struct {
	vkCode    uint32
	scanCode  uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

type mouseLLHookStruct struct {
	pt        panelFocusPoint
	mouseData uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

type panelRect struct {
	left   int32
	top    int32
	right  int32
	bottom int32
}

type panelInput struct {
	typ  uint32
	_    uint32
	data [4]uintptr
}

type panelKeyboardInput struct {
	vk        uint16
	scan      uint16
	flags     uint32
	time      uint32
	extraInfo uintptr
}

func asyncModifierBits() uint32 {
	var bits uint32
	check := func(vk uintptr, bit uint32) {
		state, _, _ := getAsyncKeyStatePanel.Call(vk)
		if state&0x8000 != 0 {
			bits |= bit
		}
	}
	check(0xA0, panelSideShiftL)
	check(0xA1, panelSideShiftR)
	check(0xA2, panelSideCtrlL)
	check(0xA3, panelSideCtrlR)
	check(0xA4, panelSideAltL)
	check(0xA5, panelSideAltR)
	check(0x5B, panelSideWinL)
	check(0x5C, panelSideWinR)
	return bits
}

func modifierMask(bits uint32) uint32 {
	var mask uint32
	if bits&(panelSideShiftL|panelSideShiftR) != 0 {
		mask |= panelModShift
	}
	if bits&(panelSideCtrlL|panelSideCtrlR) != 0 {
		mask |= panelModCtrl
	}
	if bits&(panelSideAltL|panelSideAltR) != 0 {
		mask |= panelModAlt
	}
	if bits&(panelSideWinL|panelSideWinR) != 0 {
		mask |= panelModWin
	}
	return mask
}

func (p *PanelFocus) updateModifiers(vk uint32, down bool) bool {
	var bit uint32
	switch vk {
	case 0x10: // VK_SHIFT
		if down {
			p.modBits |= panelSideShiftL | panelSideShiftR
		} else {
			p.modBits &^= panelSideShiftL | panelSideShiftR
		}
	case 0xA0:
		bit = panelSideShiftL
	case 0xA1:
		bit = panelSideShiftR
	case 0x11: // VK_CONTROL
		if down {
			p.modBits |= panelSideCtrlL | panelSideCtrlR
		} else {
			p.modBits &^= panelSideCtrlL | panelSideCtrlR
		}
	case 0xA2:
		bit = panelSideCtrlL
	case 0xA3:
		bit = panelSideCtrlR
	case 0x12: // VK_MENU
		if down {
			p.modBits |= panelSideAltL | panelSideAltR
		} else {
			p.modBits &^= panelSideAltL | panelSideAltR
		}
	case 0xA4:
		bit = panelSideAltL
	case 0xA5:
		bit = panelSideAltR
	case 0x5B:
		bit = panelSideWinL
	case 0x5C:
		bit = panelSideWinR
	default:
		return false
	}
	if bit != 0 {
		if down {
			p.modBits |= bit
		} else {
			p.modBits &^= bit
		}
	}
	p.mods = modifierMask(p.modBits)
	return true
}

func (p *PanelFocus) passesThroughHotKey(vk uint32) bool {
	hotkeys := p.passThrough.Load()
	if hotkeys == nil {
		return false
	}
	for _, hotkey := range *hotkeys {
		if hotkey.VirtualKey == vk && hotkey.Modifiers == p.mods {
			return true
		}
	}
	return false
}

// hookPointer passes the OS-owned hook payload pointer through without a
// direct uintptr-to-unsafe.Pointer conversion, which go vet flags as unsafe.
func hookPointer(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func nextHook(nCode, wParam, lParam uintptr) uintptr {
	result, _, _ := callNextHookExPanel.Call(0, nCode, wParam, lParam)
	return result
}

// forwardsKeyAsChar reports whether a key is translated here into WM_CHAR
// for the panel's focused text field. Space stays a key so NSGo's keymap sees
// it as the preview toggle whenever no text field owns the focus (after a row
// click, or while the preview is focused), while its own loop still turns a
// space typed into the search field into WM_CHAR.
func forwardsKeyAsChar(vk uint32) bool {
	return vk != 0x20
}

func keyboardHookProc(nCode, wParam, lParam uintptr) uintptr {
	if int32(nCode) < 0 {
		return nextHook(nCode, wParam, lParam)
	}
	p := activePanelFocus.Load()
	if p == nil || p.ended.Load() {
		return nextHook(nCode, wParam, lParam)
	}
	keyboard := (*kbdLLHookStruct)(hookPointer(lParam))
	if keyboard == nil {
		return nextHook(nCode, wParam, lParam)
	}
	down := wParam == wmKeyDown || wParam == wmSysKeyDown
	up := wParam == wmKeyUp || wParam == wmSysKeyUp
	if !down && !up {
		return nextHook(nCode, wParam, lParam)
	}
	if keyboard.vkCode == vkV && keyboard.flags&llkhfInjected == 0 && trackPanelV(down, p.mods) {
		return nextHook(nCode, wParam, lParam)
	}
	extended := keyboard.flags&llkhfExtended != 0
	if p.updateModifiers(keyboard.vkCode, down) {
		if p.engaged.Load() && !p.realActive.Load() {
			if visible, _, _ := isWindowVisiblePanel.Call(p.hwnd); visible != 0 {
				p.syncKeyboard()
			}
		}
		return nextHook(nCode, wParam, lParam)
	}
	if up {
		if pending := p.swallowUpVK.Load(); pending != 0 && pending == keyboard.vkCode {
			p.swallowUpVK.Store(0)
			return 1
		}
	}
	if p.realActive.Load() || !p.engaged.Load() {
		return nextHook(nCode, wParam, lParam)
	}
	if visible, _, _ := isWindowVisiblePanel.Call(p.hwnd); visible == 0 {
		return nextHook(nCode, wParam, lParam)
	}
	if p.passesThroughHotKey(keyboard.vkCode) {
		// RegisterHotKey cannot see a key after this hook returns 1; let active
		// global shortcuts reach the system so they can toggle the panel.
		return nextHook(nCode, wParam, lParam)
	}
	ctrlDown := p.mods&panelModCtrl != 0
	altDown := p.mods&panelModAlt != 0
	if p.mods&panelModWin != 0 || (altDown && !ctrlDown) {
		// Leave Win+*, Alt+Tab and global Alt hotkeys with the system.
		return nextHook(nCode, wParam, lParam)
	}
	if up {
		entry, ok := p.forwarded[keyboard.vkCode]
		if !ok {
			return nextHook(nCode, wParam, lParam)
		}
		delete(p.forwarded, keyboard.vkCode)
		if entry.kind == panelForwardKey {
			p.postPanelKey(false, keyboard.vkCode, keyboard.scanCode, extended, false, entry.alt)
		}
		return 1
	}
	if isSystemPassthroughKey(keyboard.vkCode) {
		return nextHook(nCode, wParam, lParam)
	}
	if !ctrlDown && !altDown && forwardsKeyAsChar(keyboard.vkCode) {
		layout, cjk, target := p.foregroundLayout()
		if isTextCandidateKey(keyboard.vkCode) && p.needsRealTextInput(cjk, target) {
			if p.activateForText(keyboard) {
				return 1
			}
		}
		chars, count, status := p.translateKey(keyboard, layout)
		if status == panelCharText {
			for _, char := range chars[:count] {
				postMessagePanel.Call(p.hwnd, wmChar, uintptr(char), 1)
			}
			p.forwarded[keyboard.vkCode] = panelForward{kind: panelForwardChar}
			return 1
		}
		if status == panelCharDead && p.activateForText(keyboard) {
			return 1
		}
	}
	entry, wasForwarded := p.forwarded[keyboard.vkCode]
	repeated := wasForwarded && entry.kind == panelForwardKey
	p.syncKeyboard()
	p.postPanelKey(true, keyboard.vkCode, keyboard.scanCode, extended, repeated, altDown)
	p.forwarded[keyboard.vkCode] = panelForward{kind: panelForwardKey, alt: altDown}
	return 1
}

func mouseHookProc(nCode, wParam, lParam uintptr) uintptr {
	if int32(nCode) < 0 {
		return nextHook(nCode, wParam, lParam)
	}
	p := activePanelFocus.Load()
	if p == nil || p.ended.Load() {
		return nextHook(nCode, wParam, lParam)
	}
	mouse := (*mouseLLHookStruct)(hookPointer(lParam))
	if mouse == nil {
		return nextHook(nCode, wParam, lParam)
	}
	if wParam != wmLButtonDown && wParam != wmRButtonDown && wParam != wmMButtonDown {
		return nextHook(nCode, wParam, lParam)
	}
	if visible, _, _ := isWindowVisiblePanel.Call(p.hwnd); visible == 0 {
		return nextHook(nCode, wParam, lParam)
	}
	inside := p.pointInsidePanel(mouse.pt.x, mouse.pt.y)
	if p.realActive.Load() {
		return nextHook(nCode, wParam, lParam)
	}
	if p.engaged.Load() {
		if !inside {
			p.loseFocus()
		}
		return nextHook(nCode, wParam, lParam)
	}
	if inside {
		p.Engage()
		if callback := p.callbacks.OnEngage; callback != nil {
			callback()
		}
	}
	return nextHook(nCode, wParam, lParam)
}

func isTextCandidateKey(vk uint32) bool {
	switch {
	case vk >= 0x30 && vk <= 0x39:
		return true
	case vk >= 0x41 && vk <= 0x5A:
		return true
	case vk == 0xE5:
		return true
	case vk >= 0x60 && vk <= 0x6F:
		return true
	case vk >= 0xBA && vk <= 0xC0:
		return true
	case vk >= 0xDB && vk <= 0xDF:
		return true
	case vk == 0xE2:
		return true
	default:
		return false
	}
}

func isSystemPassthroughKey(vk uint32) bool {
	switch vk {
	case 0x2C, // PrintScreen
		0x14, 0x90, 0x91, // CapsLock, NumLock, ScrollLock
		0xA6, 0xA7, 0xA8, 0xA9, 0xAA, 0xAB, 0xAC, // browser navigation
		0xAD, 0xAE, 0xAF, // volume
		0xB0, 0xB1, 0xB2, 0xB3, // media transport
		0xB4, 0xB5, 0xB6, 0xB7, // media launch
		0x5E, 0x5F, 0x88, 0x89, 0x8A, 0x8B, 0x8C, 0x8D,
		0xF6, 0xF7, 0xF8, 0xF9, 0xFA, 0xFB:
		return true
	default:
		return false
	}
}

func effectiveKeyVK(keyboard *kbdLLHookStruct) uint32 {
	if keyboard.vkCode != 0xE5 {
		return keyboard.vkCode
	}
	// An IME consumed key arrives as VK_PROCESSKEY; recover the original key
	// from its scan code for the activation replay.
	mapped, _, _ := mapVirtualKeyPanel.Call(uintptr(keyboard.scanCode), 2)
	vk := uint32(mapped) & 0xFF
	if vk == 0 || vk == 0xE5 {
		return 0
	}
	return vk
}

func (p *PanelFocus) foregroundTarget() uintptr {
	target := ForegroundWindow()
	if target == 0 || target == p.hwnd {
		return p.target.Load()
	}
	return target
}

func (p *PanelFocus) foregroundLayout() (layout uintptr, cjk bool, target uintptr) {
	target = p.foregroundTarget()
	thread, _, _ := getWindowThreadProcessID.Call(target, 0)
	layout, _, _ = getKeyboardLayoutPanel.Call(thread)
	language := uint16(layout) & 0x3FF
	switch language {
	case 0x04, 0x11, 0x12: // Chinese, Japanese, Korean
		return layout, true, target
	default:
		return layout, false, target
	}
}

func imeOpenStatus(hwnd uintptr) (open bool, ok bool) {
	if hwnd == 0 {
		return false, false
	}
	imeWindow, _, _ := immGetDefaultIMEWndPanel.Call(hwnd)
	if imeWindow == 0 {
		return false, false
	}
	var result uintptr
	success, _, _ := sendMessageTimeoutPanel.Call(
		imeWindow, wmImeControl, imcGetOpen, 0, smtoAbortHung, 20,
		uintptr(unsafe.Pointer(&result)),
	)
	if success == 0 {
		return false, false
	}
	return result != 0, true
}

func (p *PanelFocus) needsRealTextInput(cjk bool, target uintptr) bool {
	if !cjk {
		return false
	}
	if open, ok := imeOpenStatus(target); ok {
		return open
	}
	// Without a readable IME state, prefer real focus over typing Latin text
	// into a CJK input method.
	return true
}

func (p *PanelFocus) translateKey(keyboard *kbdLLHookStruct, layout uintptr) ([8]uint16, int, int) {
	var state [256]byte
	if p.mods&panelModShift != 0 {
		state[0x10] |= 0x80
		state[0xA0] |= 0x80
		state[0xA1] |= 0x80
	}
	if p.mods&panelModCtrl != 0 {
		state[0x11] |= 0x80
		state[0xA2] |= 0x80
		state[0xA3] |= 0x80
	}
	if p.mods&panelModAlt != 0 {
		state[0x12] |= 0x80
		state[0xA4] |= 0x80
		state[0xA5] |= 0x80
	}
	if caps, _, _ := getAsyncKeyStatePanel.Call(0x14); caps&1 != 0 {
		state[0x14] |= 0x01
	}
	if num, _, _ := getAsyncKeyStatePanel.Call(0x90); num&1 != 0 {
		state[0x90] |= 0x01
	}
	vk := effectiveKeyVK(keyboard)
	if vk == 0 {
		return [8]uint16{}, 0, panelCharNone
	}
	var buffer [8]uint16
	count, _, _ := toUnicodeExPanel.Call(
		uintptr(vk), uintptr(keyboard.scanCode),
		uintptr(unsafe.Pointer(&state[0])),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)), 0, layout,
	)
	n := int32(count)
	if n < 0 {
		return [8]uint16{}, 0, panelCharDead
	}
	if n == 0 {
		return [8]uint16{}, 0, panelCharNone
	}
	for _, char := range buffer[:n] {
		if char < 0x20 || char == 0x7F {
			return [8]uint16{}, 0, panelCharNone
		}
	}
	return buffer, int(n), panelCharText
}

func (p *PanelFocus) postPanelKey(down bool, vk, scan uint32, extended, repeated, alt bool) {
	message := uintptr(wmKeyDown)
	if alt {
		message = wmSysKeyDown
	}
	if !down {
		if alt {
			message = wmSysKeyUp
		} else {
			message = wmKeyUp
		}
	}
	lParam := uintptr(1) | uintptr(scan&0xFF)<<16
	if extended {
		lParam |= 1 << 24
	}
	if alt {
		lParam |= 1 << 29
	}
	if repeated {
		lParam |= 1 << 30
	}
	if !down {
		lParam |= 1<<30 | 1<<31
	}
	postMessagePanel.Call(p.hwnd, message, uintptr(vk), lParam)
}

func (p *PanelFocus) activateForText(keyboard *kbdLLHookStruct) bool {
	vk := effectiveKeyVK(keyboard)
	if vk == 0 {
		return false
	}
	p.captureTargetFocus()
	if !bringWindowForeground(p.hwnd, true) {
		return false
	}
	p.realActive.Store(true)
	p.engaged.Store(false)
	p.lost.Store(false)
	p.swallowUpVK.Store(keyboard.vkCode)
	clear(p.forwarded)
	scan := keyboard.scanCode
	extended := keyboard.flags&llkhfExtended != 0
	time.AfterFunc(45*time.Millisecond, func() {
		if p.ended.Load() || !p.realActive.Load() {
			return
		}
		sendKeyPair(vk, scan, extended)
	})
	return true
}

func sendKeyPair(vk, scan uint32, extended bool) bool {
	var inputs [2]panelInput
	flags := uint32(0)
	if extended {
		flags |= 0x0001 // KEYEVENTF_EXTENDEDKEY
	}
	for index := range inputs {
		inputs[index].typ = 1 // INPUT_KEYBOARD
		key := (*panelKeyboardInput)(unsafe.Pointer(&inputs[index].data[0]))
		key.vk = uint16(vk)
		key.scan = uint16(scan)
		key.flags = flags
		if index == 1 {
			key.flags |= 0x0002 // KEYEVENTF_KEYUP
		}
	}
	count, _, _ := sendInputPanel.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if count == 1 {
		// Only the down event made it into the input stream.
		count, _, _ = sendInputPanel.Call(1, uintptr(unsafe.Pointer(&inputs[1])), unsafe.Sizeof(inputs[1]))
		return count == 1
	}
	return count == 2
}

func (p *PanelFocus) pointInsidePanel(x, y int32) bool {
	if visible, _, _ := isWindowVisiblePanel.Call(p.hwnd); visible == 0 {
		return false
	}
	var bounds panelRect
	if ok, _, _ := getWindowRectPanel.Call(p.hwnd, uintptr(unsafe.Pointer(&bounds))); ok != 0 {
		if x >= bounds.left && x < bounds.right && y >= bounds.top && y < bounds.bottom {
			return true
		}
	}
	var argument uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		argument = uintptr(uint64(uint32(x))) | uintptr(uint64(uint32(y)))<<32
	} else {
		pt := panelFocusPoint{x: x, y: y}
		argument = uintptr(unsafe.Pointer(&pt))
	}
	window, _, _ := windowFromPointPanel.Call(argument)
	if window == 0 {
		return false
	}
	var pid uint32
	getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid == uint32(os.Getpid()) {
		return true
	}
	root, _, _ := getAncestorPanel.Call(window, gaRoot)
	return root == p.hwnd
}
