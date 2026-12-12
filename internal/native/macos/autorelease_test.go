//go:build darwin

package macos

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	autoreleaseFixtureOnce  sync.Once
	autoreleaseFixtureClass objc.Class
	autoreleaseFixtures     sync.Map
)

type autoreleaseFixture struct {
	object        objc.ID
	createdThread objc.ID
	drained       atomic.Bool
	drainedThread atomic.Uintptr
	soundActions  atomic.Int32
}

func newAutoreleaseFixture(t *testing.T, autoreleased bool) *autoreleaseFixture {
	t.Helper()
	autoreleaseFixtureOnce.Do(func() {
		var err error
		autoreleaseFixtureClass, err = objc.RegisterClass("EcoPasteAutoreleaseTestObject", class("NSObject"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("dealloc"), Fn: func(self objc.ID, _ objc.SEL) {
					if value, ok := autoreleaseFixtures.LoadAndDelete(self); ok {
						fixture := value.(*autoreleaseFixture)
						fixture.drainedThread.Store(uintptr(objc.ID(class("NSThread")).Send(sel("currentThread"))))
						fixture.drained.Store(true)
					}
					sendSuper[objc.ID](self, autoreleaseFixtureClass, sel("dealloc"))
				}},
				{Cmd: sel("bundleIdentifier"), Fn: func(objc.ID, objc.SEL) objc.ID {
					return nsString("com.example.ecopaste.pool-test")
				}},
				{Cmd: sel("localizedName"), Fn: func(objc.ID, objc.SEL) objc.ID {
					return nsString("Pool Test 应用")
				}},
				{Cmd: sel("infoDictionary"), Fn: func(objc.ID, objc.SEL) objc.ID {
					return objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"),
						nsString("2.0.0-pool-test"), nsString("CFBundleShortVersionString"))
				}},
				{Cmd: sel("persistentDomainForName:"), Fn: func(objc.ID, objc.SEL, objc.ID) objc.ID {
					languages := objc.ID(class("NSArray")).Send(sel("arrayWithObject:"), nsString("en-US"))
					return objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"), languages, nsString("AppleLanguages"))
				}},
				{Cmd: sel("stop"), Fn: func(self objc.ID, _ objc.SEL) bool {
					if value, ok := autoreleaseFixtures.Load(self); ok {
						value.(*autoreleaseFixture).soundActions.Store(1)
					}
					return true
				}},
				{Cmd: sel("play"), Fn: func(self objc.ID, _ objc.SEL) bool {
					if value, ok := autoreleaseFixtures.Load(self); ok {
						value.(*autoreleaseFixture).soundActions.CompareAndSwap(1, 2)
					}
					return true
				}},
			})
		if err != nil {
			t.Fatal(err)
		}
	})
	fixture := &autoreleaseFixture{
		object:        objc.ID(autoreleaseFixtureClass).Send(sel("new")),
		createdThread: objc.ID(class("NSThread")).Send(sel("currentThread")),
	}
	autoreleaseFixtures.Store(fixture.object, fixture)
	if autoreleased {
		fixture.object.Send(sel("autorelease"))
	}
	return fixture
}

func assertAutoreleaseDrained(t *testing.T, fixture *autoreleaseFixture) {
	t.Helper()
	if fixture == nil {
		t.Error("native fixture was not called")
		return
	}
	if !fixture.drained.Load() {
		t.Error("native temporary survived the public call's autorelease pool")
		return
	}
	if got := fixture.drainedThread.Load(); got != uintptr(fixture.createdThread) {
		t.Errorf("native temporary drained on thread %x, created on %x", got, fixture.createdThread)
	}
}

// Only this test process's native getter changes; the named pasteboard and
// synthetic metadata never access the user's clipboard, defaults or audio.
func withNativeGetter(t *testing.T, target objc.Class, name string, classMethod bool, replacement any, run func()) {
	t.Helper()
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var findMethod func(objc.Class, objc.SEL) uintptr
	var replaceImplementation func(uintptr, objc.IMP) objc.IMP
	getter := "class_getInstanceMethod"
	if classMethod {
		getter = "class_getClassMethod"
	}
	purego.RegisterLibFunc(&findMethod, lib, getter)
	purego.RegisterLibFunc(&replaceImplementation, lib, "method_setImplementation")
	method := findMethod(target, sel(name))
	if method == 0 {
		t.Fatalf("native method %s is unavailable", name)
	}
	previous := replaceImplementation(method, objc.NewIMP(replacement))
	defer replaceImplementation(method, previous)
	run()
}
