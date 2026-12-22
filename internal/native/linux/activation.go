//go:build linux

package linux

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GTK toplevel helpers for Wayland portal shortcuts and panel focus tracking.
//
// GNOME refuses to raise and focus an existing window shown from another
// window without an xdg-activation token; the GlobalShortcuts portal provides
// one with every Activated signal. gtk_window_set_startup_id stores that token
// on the window, and GTK hands it to the Wayland backend when the window maps,
// which activates the toplevel through xdg_activation_v1.
//
// GTK must be called on its main thread. The engine loop runs app.Post
// callbacks on its own goroutine, so GTK work is queued through g_idle_add,
// which GLib dispatches on the thread that runs the GTK main context.
var (
	activationOnce sync.Once
	activationOK   bool
	activationAPI  struct {
		idleAdd       func(fn uintptr, data uintptr) uint32
		listToplevels func() uintptr
		getTitle      func(window uintptr) uintptr
		getTitlebar   func(window uintptr) uintptr
		setVisible    func(widget uintptr, visible int32)
		setStartupID  func(window uintptr, startupID uintptr)
		isActive      func(window uintptr) int32
		gSListFree    func(list uintptr)
	}

	activationCallbackOnce sync.Once
	activationCallback     uintptr
	activationQueueMu      sync.Mutex
	activationNextID       uintptr
	activationQueue        = map[uintptr]*activationRequest{}
)

type activationRequest struct {
	title string
	token string
	query func(bool)
	run   func()
}

type gsList struct {
	data uintptr
	next uintptr
}

func runActivationRequest(data uintptr) {
	activationQueueMu.Lock()
	request := activationQueue[data]
	delete(activationQueue, data)
	activationQueueMu.Unlock()
	if request == nil {
		return
	}
	if request.run != nil {
		request.run()
		return
	}
	if request.query != nil {
		window := findToplevel(request.title)
		active := window != 0 && activationAPI.isActive(window) != 0
		request.query(active)
		return
	}
	window := findToplevel(request.title)
	if window == 0 {
		return
	}
	raw := cStringBytes(request.token)
	activationAPI.setStartupID(window, uintptr(unsafe.Pointer(&raw[0])))
	runtime.KeepAlive(raw)
}

func activationIdle(data uintptr) int32 {
	runActivationRequest(data)
	return 0
}

func loadActivation() {
	var (
		gtk  uintptr
		glib uintptr
		err  error
	)
	for _, name := range []string{"libgtk-4.so.1", "libgtk-4.so"} {
		if gtk, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil && gtk != 0 {
			break
		}
	}
	if err != nil || gtk == 0 {
		return
	}
	for _, name := range []string{"libglib-2.0.so.0", "libglib-2.0.so"} {
		if glib, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil && glib != 0 {
			break
		}
	}
	if err != nil || glib == 0 {
		return
	}
	purego.RegisterLibFunc(&activationAPI.idleAdd, glib, "g_idle_add")
	symbols := []struct {
		name string
		dst  any
	}{
		{"gtk_window_list_toplevels", &activationAPI.listToplevels},
		{"gtk_window_get_title", &activationAPI.getTitle},
		{"gtk_window_get_titlebar", &activationAPI.getTitlebar},
		{"gtk_widget_set_visible", &activationAPI.setVisible},
		{"gtk_window_set_startup_id", &activationAPI.setStartupID},
		{"gtk_window_is_active", &activationAPI.isActive},
		{"g_slist_free", &activationAPI.gSListFree},
	}
	for _, symbol := range symbols {
		if address, err := purego.Dlsym(gtk, symbol.name); err != nil || address == 0 {
			return
		}
		purego.RegisterLibFunc(symbol.dst, gtk, symbol.name)
	}
	activationCallbackOnce.Do(func() {
		activationCallback = purego.NewCallback(activationIdle)
	})
	activationOK = true
}

func cStringBytes(value string) []byte {
	return append([]byte(value), 0)
}

func activationPointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func goStringAt(pointer uintptr) string {
	if pointer == 0 {
		return ""
	}
	length := 0
	for *(*byte)(activationPointer(pointer + uintptr(length))) != 0 {
		length++
	}
	if length == 0 {
		return ""
	}
	return string(unsafe.Slice((*byte)(activationPointer(pointer)), length))
}

func findToplevel(title string) uintptr {
	head := activationAPI.listToplevels()
	if head == 0 {
		return 0
	}
	defer activationAPI.gSListFree(head)
	for node := head; node != 0; {
		entry := (*gsList)(activationPointer(node))
		if entry.data != 0 && goStringAt(activationAPI.getTitle(entry.data)) == title {
			return entry.data
		}
		node = entry.next
	}
	return 0
}

func enqueueActivation(request *activationRequest) bool {
	activationOnce.Do(loadActivation)
	if !activationOK {
		return false
	}
	activationQueueMu.Lock()
	activationNextID++
	id := activationNextID
	activationQueue[id] = request
	activationQueueMu.Unlock()
	if activationAPI.idleAdd(activationCallback, id) == 0 {
		activationQueueMu.Lock()
		delete(activationQueue, id)
		activationQueueMu.Unlock()
		return false
	}
	return true
}

// runOnGTKThread queues fn onto the GTK main thread through the same idle
// source used by toplevel activation. It may be called from any goroutine.
func runOnGTKThread(fn func()) bool {
	if fn == nil {
		return false
	}
	return enqueueActivation(&activationRequest{run: fn})
}

// PrepareToplevelActivation attaches an xdg-activation token to the GTK
// toplevel whose title matches title. It may be called from any goroutine;
// the GTK call is queued onto the GTK main thread.
func PrepareToplevelActivation(title, token string) bool {
	if token == "" || title == "" {
		return false
	}
	return enqueueActivation(&activationRequest{title: title, token: token})
}

// QueryToplevelActive reports whether the GTK toplevel whose title matches
// title currently has keyboard focus. The answer is delivered from the GTK
// main thread through done; it may be called from any goroutine.
func QueryToplevelActive(title string, done func(bool)) bool {
	if title == "" || done == nil {
		return false
	}
	return enqueueActivation(&activationRequest{title: title, query: done})
}

// HideToplevelTitleBar hides the title bar GTK draws for every toplevel whose
// title matches any of titles, leaving the window content in place. NSGo
// installs a GtkHeaderBar above the application menu bar when window
// constraints need one, so hiding that widget removes the system-drawn title
// bar without disturbing the menu bar. It may be called from any goroutine;
// the GTK call runs on the GTK main thread.
func HideToplevelTitleBar(titles ...string) bool {
	wanted := make(map[string]struct{}, len(titles))
	for _, title := range titles {
		if title != "" {
			wanted[title] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return false
	}
	return runOnGTKThread(func() {
		head := activationAPI.listToplevels()
		if head == 0 {
			return
		}
		defer activationAPI.gSListFree(head)
		for node := head; node != 0; {
			entry := (*gsList)(activationPointer(node))
			if entry.data != 0 {
				if _, ok := wanted[goStringAt(activationAPI.getTitle(entry.data))]; ok {
					if titlebar := activationAPI.getTitlebar(entry.data); titlebar != 0 {
						activationAPI.setVisible(titlebar, 0)
					}
				}
			}
			node = entry.next
		}
	})
}
