//go:build windows

package windows

import (
	"fmt"
	"math"
	"sync"
	"syscall"
	"unsafe"
)

const (
	panelGapPoints         = 10
	panelWmPaint           = 0x000F
	panelWmMove            = 0x0003
	panelWmMouseActivate   = 0x0021
	panelWmNcDestroy       = 0x0082
	panelWmLButtonDown     = 0x0201
	panelWmLButtonUp       = 0x0202
	panelWmMouseMove       = 0x0200
	panelWmCaptureChanged  = 0x0215
	panelWmNcLButtonDown   = 0x00A1
	panelWmNcLButtonUp     = 0x00A2
	panelWmNcLButtonDblClk = 0x00A3
	panelHtCaption         = 2
	panelMaNoActivate      = 3
	panelGwlWndProc        = ^uintptr(3)  // GWLP_WNDPROC (-4)
	panelGwlExStyle        = ^uintptr(19) // GWL_EXSTYLE (-20)
	panelGwlHwndParent     = ^uintptr(7)  // GWLP_HWNDPARENT (-8)
	panelWsExNoActivate    = 0x08000000
	panelSwpNoSize         = 0x0001
	panelSwpNoZOrder       = 0x0004
	panelSwpNoActivate     = 0x0010
	panelSwpNoSendChange   = 0x0400
)

var (
	panelUser32               = syscall.NewLazyDLL("user32.dll")
	panelSetWindowLongPtrW    = panelUser32.NewProc("SetWindowLongPtrW")
	panelGetWindowLongPtrW    = panelUser32.NewProc("GetWindowLongPtrW")
	panelCallWindowProcW      = panelUser32.NewProc("CallWindowProcW")
	panelDefWindowProcW       = panelUser32.NewProc("DefWindowProcW")
	panelGetWindowRect        = panelUser32.NewProc("GetWindowRect")
	panelSetWindowPos         = panelUser32.NewProc("SetWindowPos")
	panelIsIconic             = panelUser32.NewProc("IsIconic")
	panelGetDpiForWindow      = panelUser32.NewProc("GetDpiForWindow")
	panelGetForegroundWindow  = panelUser32.NewProc("GetForegroundWindow")
	panelSetCapture           = panelUser32.NewProc("SetCapture")
	panelReleaseCapture       = panelUser32.NewProc("ReleaseCapture")
	panelGetCursorPos         = panelUser32.NewProc("GetCursorPos")
	panelSetForegroundWindow  = panelUser32.NewProc("SetForegroundWindow")
	panelPostMessageW         = panelUser32.NewProc("PostMessageW")
	panelSubclassCallbackOnce = syscall.NewCallback(panelSubclassProc)
)

type panelPoint struct {
	X, Y int32
}

type panelBindingRect struct {
	Left, Top, Right, Bottom int32
}

type panelWindowBinding struct {
	owner       uintptr
	capsule     uintptr
	blankDrag   func(x, y float64) bool
	syncing     bool
	dragging    bool
	dragOffsetX int32
	dragOffsetY int32
}

type panelSubclass struct {
	orig    uintptr
	binding *panelWindowBinding
	capsule bool
}

var (
	panelSubclassesMu sync.RWMutex
	panelSubclasses   = make(map[uintptr]*panelSubclass)
)

// BindPanelWindows binds a capsule window to its main panel window: the
// capsule is non-activating, stays owned by the main window, and moves the
// main window with it when dragged (and follows when the main window moves).
// Windows owned windows do not follow owner moves by themselves. blankDrag,
// when not nil, reports whether a main-window client point in points is empty
// list background so presses there can drag the window like the caption area.
func BindPanelWindows(owner, capsule uintptr, blankDrag func(x, y float64) bool) error {
	if owner == 0 || capsule == 0 {
		return fmt.Errorf("panel window binding needs both window handles")
	}
	panelSubclassesMu.RLock()
	_, ownerBound := panelSubclasses[owner]
	_, capsuleBound := panelSubclasses[capsule]
	panelSubclassesMu.RUnlock()
	if ownerBound || capsuleBound {
		return nil
	}

	for _, hwnd := range []uintptr{owner, capsule} {
		exStyle, _, _ := panelGetWindowLongPtrW.Call(hwnd, panelGwlExStyle)
		_, _, _ = panelSetWindowLongPtrW.Call(hwnd, panelGwlExStyle, exStyle|panelWsExNoActivate)
	}
	// NSGo panels have no parent option; make the capsule an owned popup so it
	// stays above the main panel and hides with it.
	_, _, _ = panelSetWindowLongPtrW.Call(capsule, panelGwlHwndParent, owner)

	binding := &panelWindowBinding{owner: owner, capsule: capsule, blankDrag: blankDrag}
	if err := installPanelSubclass(capsule, binding, true); err != nil {
		return err
	}
	if err := installPanelSubclass(owner, binding, false); err != nil {
		removePanelSubclass(capsule)
		return err
	}
	return nil
}

// PaintHiddenPanelWindow queues a paint of a hidden panel window so the frame
// its views hold now reaches the compositor before the window is shown again.
// Windows sends no WM_PAINT to hidden windows, so a panel parked at zero
// opacity would otherwise keep its last opaque frame until ShowWindow has
// already revealed it. Posting the paint keeps it behind the batch that
// carries the zero opacity in the window's message queue.
func PaintHiddenPanelWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	ok, _, _ := panelPostMessageW.Call(hwnd, panelWmPaint, 0, 0)
	return ok != 0
}

func installPanelSubclass(hwnd uintptr, binding *panelWindowBinding, capsule bool) error {
	panelSubclassesMu.Lock()
	defer panelSubclassesMu.Unlock()
	orig, _, callErr := panelSetWindowLongPtrW.Call(hwnd, panelGwlWndProc, panelSubclassCallbackOnce)
	if orig == 0 {
		return fmt.Errorf("subclass panel window: %v", callErr)
	}
	panelSubclasses[hwnd] = &panelSubclass{orig: orig, binding: binding, capsule: capsule}
	return nil
}

func removePanelSubclass(hwnd uintptr) {
	panelSubclassesMu.Lock()
	sub, ok := panelSubclasses[hwnd]
	delete(panelSubclasses, hwnd)
	panelSubclassesMu.Unlock()
	if ok && sub.orig != 0 {
		_, _, _ = panelSetWindowLongPtrW.Call(hwnd, panelGwlWndProc, sub.orig)
	}
}

func panelSubclassProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	panelSubclassesMu.RLock()
	sub := panelSubclasses[hwnd]
	panelSubclassesMu.RUnlock()
	if sub == nil {
		ret, _, _ := panelDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}
	if msg == panelWmMouseActivate {
		return panelMaNoActivate
	}
	if msg == panelWmCaptureChanged {
		sub.binding.dragging = false
	}
	if !sub.capsule && msg == panelWmLButtonDown && sub.binding.blankDrag != nil {
		if sub.binding.blankDragAt(hwnd, lParam) && sub.binding.startDrag(hwnd) {
			return 0
		}
	}
	if sub.binding.handleDragMessage(hwnd, msg, wParam) {
		return 0
	}
	if msg == panelWmMove && !sub.binding.syncing {
		sub.binding.syncFrom(hwnd, sub.capsule)
	}
	ret, _, _ := panelCallWindowProcW.Call(sub.orig, hwnd, msg, wParam, lParam)
	if msg == panelWmNcDestroy {
		panelSubclassesMu.Lock()
		delete(panelSubclasses, hwnd)
		panelSubclassesMu.Unlock()
	}
	return ret
}

func (b *panelWindowBinding) blankDragAt(hwnd, lParam uintptr) bool {
	x := int16(lParam & 0xFFFF)
	y := int16(lParam >> 16 & 0xFFFF)
	dpi, _, _ := panelGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	scale := 96 / float64(dpi)
	return b.blankDrag(float64(x)*scale, float64(y)*scale)
}

func (b *panelWindowBinding) startDrag(hwnd uintptr) bool {
	if b.dragging {
		return false
	}
	var point panelPoint
	if ok, _, _ := panelGetCursorPos.Call(uintptr(unsafe.Pointer(&point))); ok == 0 {
		return false
	}
	var rect panelBindingRect
	if ok, _, _ := panelGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return false
	}
	b.dragging = true
	b.dragOffsetX = rect.Left - point.X
	b.dragOffsetY = rect.Top - point.Y
	panelSetCapture.Call(hwnd)
	// Own the drag instead of handing it to DefWindowProc's move loop, which
	// activates these WS_EX_NOACTIVATE panels and takes the foreground.
	return true
}

func (b *panelWindowBinding) handleDragMessage(hwnd, msg, wParam uintptr) bool {
	switch msg {
	case panelWmNcLButtonDown, panelWmNcLButtonDblClk:
		if wParam != panelHtCaption {
			return false
		}
		return b.startDrag(hwnd)
	case panelWmMouseMove:
		if !b.dragging {
			return false
		}
		var point panelPoint
		if ok, _, _ := panelGetCursorPos.Call(uintptr(unsafe.Pointer(&point))); ok == 0 {
			return false
		}
		x, y := point.X+b.dragOffsetX, point.Y+b.dragOffsetY
		const flags = panelSwpNoSize | panelSwpNoZOrder | panelSwpNoActivate | panelSwpNoSendChange
		_, _, _ = panelSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, flags)
		b.syncFrom(hwnd, hwnd == b.capsule)
		return true
	case panelWmLButtonUp, panelWmNcLButtonUp:
		if !b.dragging {
			return false
		}
		b.dragging = false
		panelReleaseCapture.Call()
		if !EngagePanelFocus() {
			if fg, _, _ := panelGetForegroundWindow.Call(); fg != b.owner {
				panelSetForegroundWindow.Call(b.owner)
			}
		}
		return true
	}
	return false
}

func (b *panelWindowBinding) syncFrom(hwnd uintptr, capsuleMoved bool) {
	if hwnd != b.owner && hwnd != b.capsule {
		return
	}
	ownerIconic, _, _ := panelIsIconic.Call(b.owner)
	capsuleIconic, _, _ := panelIsIconic.Call(b.capsule)
	if ownerIconic != 0 || capsuleIconic != 0 {
		return
	}
	var ownerRect, capsuleRect panelBindingRect
	if r, _, _ := panelGetWindowRect.Call(b.owner, uintptr(panelBindingRectPtr(&ownerRect))); r == 0 {
		return
	}
	if r, _, _ := panelGetWindowRect.Call(b.capsule, uintptr(panelBindingRectPtr(&capsuleRect))); r == 0 {
		return
	}
	capsuleHeight := capsuleRect.Bottom - capsuleRect.Top
	if capsuleHeight <= 0 {
		return
	}
	gap := panelGapPixels(b.capsule)
	const flags = panelSwpNoSize | panelSwpNoZOrder | panelSwpNoActivate | panelSwpNoSendChange
	b.syncing = true
	defer func() { b.syncing = false }()
	if capsuleMoved {
		targetTop := capsuleRect.Top + capsuleHeight + gap
		if ownerRect.Left == capsuleRect.Left && ownerRect.Top == targetTop {
			return
		}
		_, _, _ = panelSetWindowPos.Call(b.owner, 0, uintptr(capsuleRect.Left), uintptr(targetTop), 0, 0, flags)
		return
	}
	targetTop := ownerRect.Top - gap - capsuleHeight
	if capsuleRect.Left == ownerRect.Left && capsuleRect.Top == targetTop {
		return
	}
	panelSetWindowPos.Call(b.capsule, 0, uintptr(ownerRect.Left), uintptr(targetTop), 0, 0, flags)
}

func panelGapPixels(hwnd uintptr) int32 {
	dpi, _, _ := panelGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	return int32(math.Round(float64(panelGapPoints) * float64(dpi) / 96))
}

func panelBindingRectPtr(v *panelBindingRect) uintptr {
	return uintptr(unsafe.Pointer(v))
}
