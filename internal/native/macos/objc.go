//go:build darwin

package macos

import (
	"reflect"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// CGPoint, CGSize and CGRect match CoreGraphics' layout on 64-bit Apple
// platforms.
type CGPoint struct {
	X, Y float64
}

type CGSize struct {
	Width, Height float64
}

type CGRect struct {
	Origin CGPoint
	Size   CGSize
}

type NSRange struct {
	Location uint64
	Length   uint64
}

var (
	cfStringCreateWithBytes func(alloc uintptr, bytes *byte, numBytes int64, encoding uint32, external bool) uintptr
	msgSendSuper2           uintptr
	msgSendSymbol           uintptr
	objcLibrary             uintptr
	objcSetAssociatedObject func(object, key, value, policy uintptr)
	objcGetAssociatedObject func(object, key uintptr) uintptr

	classNSFont        objc.Class
	classNSColor       objc.Class
	classNSBox         objc.Class
	classNSTextField   objc.Class
	classNSString      objc.Class
	runLoopCommonModes objc.ID

	utf8StringEncoding      = uint32(0x08000100)
	windowDidBecomeKey      = "NSWindowDidBecomeKeyNotification"
	windowDidResignKey      = "NSWindowDidResignKeyNotification"
	windowDidOrderOffScreen = "NSWindowDidOrderOffScreenNotification"
	// AppKit exposes NSWindowDidOrderOnScreenNotification; its exported
	// value is the private name below.
	windowDidOrderOnScreen = "_NSWindowDidBecomeVisible"
)

func init() {
	for _, path := range []string{
		"/System/Library/Frameworks/Foundation.framework/Foundation",
		"/System/Library/Frameworks/AppKit.framework/AppKit",
	} {
		if _, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			panic(err)
		}
	}
	// Use Foundation's common-modes constant; its C symbol name would
	// register a separate mode that the application never runs.
	commonModes, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSRunLoopCommonModes")
	if err != nil {
		panic(err)
	}
	runLoopCommonModes = **(**objc.ID)(unsafe.Pointer(&commonModes))
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&cfStringCreateWithBytes, cf, "CFStringCreateWithBytes")

	libobjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	objcLibrary = libobjc
	if msgSendSuper2, err = purego.Dlsym(libobjc, "objc_msgSendSuper2"); err != nil {
		panic(err)
	}
	if msgSendSymbol, err = purego.Dlsym(libobjc, "objc_msgSend"); err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&objcSetAssociatedObject, libobjc, "objc_setAssociatedObject")
	purego.RegisterLibFunc(&objcGetAssociatedObject, libobjc, "objc_getAssociatedObject")

	classNSFont = class("NSFont")
	classNSColor = class("NSColor")
	classNSBox = class("NSBox")
	classNSTextField = class("NSTextField")
	classNSString = class("NSString")
}

// class returns a registered class, which every AppKit class is once
// the framework is loaded.
func class(name string) objc.Class {
	c := objc.GetClass(name)
	if c == 0 {
		panic("appkit: class not found: " + name)
	}
	return c
}

func nsString(s string) objc.ID {
	if s == "" {
		return objc.ID(classNSString).Send(sel("string"))
	}
	b := []byte(s)
	ref := cfStringCreateWithBytes(0, &b[0], int64(len(b)), utf8StringEncoding, false)
	return objc.ID(ref).Send(sel("autorelease"))
}

func goString(id objc.ID) string {
	if id == 0 {
		return ""
	}
	p := send[*byte](id, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func unsafeSlice(p *byte, n uint) []byte {
	return unsafe.Slice(p, int(n))
}

func setFrame(view objc.ID, x, y, width, height float64) {
	view.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: x, Y: y}, Size: CGSize{Width: width, Height: height}})
}

func bounds(view objc.ID) CGRect {
	return send[CGRect](view, sel("bounds"))
}

func systemFont(size float64) objc.ID {
	return objc.ID(classNSFont).Send(sel("systemFontOfSize:"), size)
}

// superReceiver is the objc_super layout objc_msgSendSuper2 expects.
type superReceiver struct {
	_        structs.HostLayout
	receiver objc.ID
	class    objc.Class
}

// superSends keeps one registered binding per instantiation: purego's
// RegisterFunc reflects on every call, and AppKit invokes these overrides
// for every hover and focus change.
var superSends sync.Map

// sendSuper calls cmd on the superclass of the class self was made
// from, even when AppKit has replaced self's class since.
func sendSuper[T any](self objc.ID, own objc.Class, cmd objc.SEL, args ...any) T {
	var fn func(super *superReceiver, cmd objc.SEL, args ...any) T
	key := reflect.TypeOf(fn)
	if cached, ok := superSends.Load(key); ok {
		fn = cached.(func(super *superReceiver, cmd objc.SEL, args ...any) T)
	} else {
		purego.RegisterFunc(&fn, msgSendSuper2)
		superSends.Store(key, fn)
	}
	return fn(&superReceiver{receiver: self, class: own}, cmd, args...)
}

// sendBindings keeps one registered C binding per result type. purego's
// generic objc.Send registers its wrapper again on every call, which costs a
// reflection round trip and a dozen allocations per message; view code sends
// hundreds of messages per reload.
var (
	sendMu       sync.Mutex
	sendBindings sync.Map
)

// send sends selector to id and returns the result as T. args are passed to
// objc_msgSend unchanged, so they must already be C-compatible values.
func send[T any](id objc.ID, selector objc.SEL, args ...any) T {
	var fn func(objc.ID, objc.SEL, ...any) T
	key := reflect.TypeOf(fn)
	if cached, ok := sendBindings.Load(key); ok {
		return cached.(func(objc.ID, objc.SEL, ...any) T)(id, selector, args...)
	}
	sendMu.Lock()
	defer sendMu.Unlock()
	if cached, ok := sendBindings.Load(key); ok {
		return cached.(func(objc.ID, objc.SEL, ...any) T)(id, selector, args...)
	}
	symbol := msgSendSymbol
	if runtime.GOARCH == "amd64" && returnsLargeStruct[T]() {
		// amd64 returns structures larger than 16 bytes through a hidden
		// pointer and needs the stret entry point.
		if stret, err := purego.Dlsym(objcLibrary, "objc_msgSend_stret"); err == nil {
			symbol = stret
		}
	}
	var bound func(objc.ID, objc.SEL, ...any) T
	purego.RegisterFunc(&bound, symbol)
	sendBindings.Store(key, bound)
	return bound(id, selector, args...)
}

func returnsLargeStruct[T any]() bool {
	returnType := reflect.TypeOf((*T)(nil)).Elem()
	return returnType.Kind() == reflect.Struct && returnType.Size() > 16
}

// selectorCache holds one registration per selector name. Object names never
// change at runtime, and objc.RegisterName reflects through the runtime on
// every call, which shows up in row-heavy view work.
var selectorCache sync.Map

func sel(name string) objc.SEL {
	if cached, ok := selectorCache.Load(name); ok {
		return cached.(objc.SEL)
	}
	selector := objc.RegisterName(name)
	selectorCache.Store(name, selector)
	return selector
}
