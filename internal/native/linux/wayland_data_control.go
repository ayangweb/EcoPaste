//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

const (
	waylandPollTimeoutMillis = 25
	waylandMaxReadBytes      = 64 << 20
	waylandMarshalDestroy    = 1
)

var (
	// ErrWaylandClipboardUnavailable reports a compositor such as GNOME
	// Mutter that does not expose wlr-data-control or ext-data-control.
	ErrWaylandClipboardUnavailable = errors.New("Wayland compositor does not offer the data-control protocol")
	ErrWaylandClipboardClosed      = errors.New("Wayland clipboard watcher is closed")
	// ErrWaylandSelectionChanged means the selection changed while a MIME
	// type was being requested or transferred; callers should read the new
	// selection revision instead of capturing a partial snapshot.
	ErrWaylandSelectionChanged = errors.New("Wayland clipboard selection changed")
)

var (
	waylandCallbacksOnce     sync.Once
	waylandRegistryListeners [2]uintptr
	waylandDeviceListeners   [4]uintptr
	waylandOfferListeners    [1]uintptr
	waylandSeatListeners     [2]uintptr
	waylandSourceListeners   [2]uintptr
)

func ensureWaylandCallbacks() {
	waylandCallbacksOnce.Do(func() {
		waylandRegistryListeners = [2]uintptr{
			purego.NewCallback(waylandRegistryGlobal),
			purego.NewCallback(waylandRegistryGlobalRemove),
		}
		waylandDeviceListeners = [4]uintptr{
			purego.NewCallback(waylandDeviceDataOffer),
			purego.NewCallback(waylandDeviceSelection),
			purego.NewCallback(waylandDeviceFinished),
			purego.NewCallback(waylandDevicePrimarySelection),
		}
		waylandOfferListeners = [1]uintptr{
			purego.NewCallback(waylandOfferMime),
		}
		waylandSeatListeners = [2]uintptr{
			purego.NewCallback(waylandSeatCapabilities),
			purego.NewCallback(waylandSeatName),
		}
		waylandSourceListeners = [2]uintptr{
			purego.NewCallback(waylandSourceSend),
			purego.NewCallback(waylandSourceCancelled),
		}
	})
}

func waylandListenerAddress(listeners []uintptr) uintptr {
	return uintptr(unsafe.Pointer(&listeners[0]))
}

func waylandWatcherByHandle(handle uintptr) *WaylandClipboard {
	value, ok := waylandWatchers.Load(handle)
	if !ok {
		return nil
	}
	watcher, _ := value.(*WaylandClipboard)
	return watcher
}

func waylandString(value *byte) string {
	if value == nil {
		return ""
	}
	length := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(value), length)) != 0 {
		length++
	}
	if length == 0 {
		return ""
	}
	return string(unsafe.Slice(value, length))
}

func waylandRegistryGlobal(data, _ uintptr, name uint32, iface *byte, version uint32) {
	watcher := waylandWatcherByHandle(data)
	if watcher == nil || iface == nil {
		return
	}
	switch waylandString(iface) {
	case "wl_seat":
		if watcher.seatGlobal == 0 {
			watcher.seatGlobal = name
		}
	case "ext_data_control_manager_v1":
		if watcher.extGlobal == 0 {
			watcher.extGlobal = name
		}
	case "zwlr_data_control_manager_v1":
		if watcher.wlrGlobal == 0 {
			watcher.wlrGlobal = name
		}
	}
}

func waylandRegistryGlobalRemove(_ uintptr, _ uintptr, _ uint32) {}

func waylandSeatCapabilities(_ uintptr, _ uintptr, _ uint32) {}

func waylandSeatName(_ uintptr, _ uintptr, _ *byte) {}

func waylandDeviceDataOffer(data, _ uintptr, offer uintptr) {
	watcher := waylandWatcherByHandle(data)
	if watcher == nil || offer == 0 {
		return
	}
	watcher.offers[offer] = &waylandClipboardOffer{proxy: offer}
	watcher.api.addListener(offer, waylandListenerAddress(waylandOfferListeners[:]), data)
}

func waylandOfferMime(data, offer uintptr, mime *byte) {
	watcher := waylandWatcherByHandle(data)
	if watcher == nil || mime == nil {
		return
	}
	if state := watcher.offers[offer]; state != nil {
		state.mimes = append(state.mimes, waylandString(mime))
	}
}

func waylandDeviceSelection(data, _ uintptr, offer uintptr) {
	if watcher := waylandWatcherByHandle(data); watcher != nil {
		watcher.setSelection(offer)
	}
}

func waylandDeviceFinished(_ uintptr, _ uintptr) {}

func waylandDevicePrimarySelection(data, _ uintptr, offer uintptr) {
	if watcher := waylandWatcherByHandle(data); watcher != nil && offer != 0 {
		watcher.destroyOffer(offer)
	}
}

func waylandSourceSend(data, source uintptr, mime *byte, fd int32) {
	if fd < 0 {
		return
	}
	file := os.NewFile(uintptr(fd), "wayland-clipboard-source")
	if file == nil {
		unix.Close(int(fd))
		return
	}
	watcher := waylandWatcherByHandle(data)
	var payload []byte
	if watcher != nil {
		if state := watcher.sources[source]; state != nil {
			payload = state.data[waylandString(mime)]
		}
	}
	// The compositor expects the receiver to close the write end so it sees
	// EOF; serving it off the event loop keeps other selection traffic moving.
	go func() {
		defer file.Close()
		if len(payload) > 0 {
			_, _ = file.Write(payload)
		}
	}()
}

func waylandSourceCancelled(data, source uintptr) {
	watcher := waylandWatcherByHandle(data)
	if watcher == nil {
		return
	}
	if _, ok := watcher.sources[source]; !ok {
		return
	}
	delete(watcher.sources, source)
	if watcher.currentSource == source {
		watcher.currentSource = 0
	}
	// source.destroy is opcode 1; the marshal flag destroys the local proxy too.
	watcher.api.marshal(source, 1, 0, 1, waylandMarshalDestroy, 0)
}

type waylandClipboardSource struct {
	data map[string][]byte
}

type waylandSelectionRequest struct {
	mimes []string
	data  map[string][]byte
	reply chan error
}

type waylandClipboardOffer struct {
	proxy uintptr
	mimes []string
}

type waylandReceiveResult struct {
	file *os.File
	err  error
}

type waylandReceiveRequest struct {
	ctx      context.Context
	revision uint64
	mime     string
	reply    chan waylandReceiveResult
}

func (r waylandReceiveRequest) respond(file *os.File, err error) {
	// The reply channel is buffered so the event loop never blocks on a caller
	// that timed out; the caller drains and closes any late pipe file.
	r.reply <- waylandReceiveResult{file: file, err: err}
}

// WaylandClipboard watches the Wayland selection through wlr-data-control or
// ext-data-control. Unlike GTK's clipboard API it can see and read selections
// while another application is focused, which is required for background
// clipboard capture on Wayland. It can also take ownership of the selection
// through SetSelection so callers can publish payloads with several MIME
// representations that the single-format GTK clipboard path cannot carry.
type WaylandClipboard struct {
	api      *waylandClientAPI
	protocol *waylandDataControlProtocol
	handle   uintptr

	display  uintptr
	registry uintptr
	seat     uintptr
	manager  uintptr
	device   uintptr

	seatGlobal uint32
	extGlobal  uint32
	wlrGlobal  uint32

	offers        map[uintptr]*waylandClipboardOffer
	currentOffer  uintptr
	sources       map[uintptr]*waylandClipboardSource
	currentSource uintptr

	mu         sync.RWMutex
	generation uint64
	mimes      []string

	changes   atomic.Int64
	receive   chan waylandReceiveRequest
	selection chan waylandSelectionRequest
	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// NewWaylandClipboard connects to the Wayland display named by the session
// environment and starts watching its selection. It fails with
// ErrWaylandClipboardUnavailable when the compositor exposes neither
// data-control protocol (for example GNOME Mutter).
func NewWaylandClipboard(ctx context.Context) (*WaylandClipboard, error) {
	api, err := loadWaylandClientAPI()
	if err != nil {
		return nil, err
	}
	watcher := &WaylandClipboard{
		api: api, handle: uintptr(waylandHandleSeq.Add(1)),
		offers:    map[uintptr]*waylandClipboardOffer{},
		sources:   map[uintptr]*waylandClipboardSource{},
		receive:   make(chan waylandReceiveRequest, 8),
		selection: make(chan waylandSelectionRequest, 4),
		stop:      make(chan struct{}), done: make(chan struct{}),
	}
	waylandWatchers.Store(watcher.handle, watcher)
	fail := func(cause error) (*WaylandClipboard, error) {
		if watcher.display != 0 {
			api.disconnect(watcher.display)
		}
		waylandWatchers.Delete(watcher.handle)
		return nil, cause
	}

	watcher.display = api.connect(0)
	if watcher.display == 0 {
		return fail(errors.New("connect to Wayland display: WAYLAND_DISPLAY is unavailable"))
	}
	var args [4]uintptr
	watcher.registry = api.marshal(watcher.display, 1, uintptr(unsafe.Pointer(api.registryIface)), 1, 0, uintptr(unsafe.Pointer(&args[0])))
	if watcher.registry == 0 {
		return fail(errors.New("create Wayland registry"))
	}
	if api.addListener(watcher.registry, waylandListenerAddress(waylandRegistryListeners[:]), watcher.handle) != 0 {
		return fail(errors.New("listen to Wayland registry"))
	}
	if api.roundtrip(watcher.display) < 0 {
		return fail(fmt.Errorf("read Wayland registry: %w", waylandDisplayError(api, watcher.display)))
	}

	var managerGlobal uint32
	switch {
	case watcher.extGlobal != 0:
		watcher.protocol = waylandExtProtocol
		managerGlobal = watcher.extGlobal
	case watcher.wlrGlobal != 0:
		watcher.protocol = waylandWLRProtocol
		managerGlobal = watcher.wlrGlobal
	default:
		return fail(ErrWaylandClipboardUnavailable)
	}
	if watcher.seatGlobal == 0 {
		return fail(errors.New("Wayland compositor has no wl_seat"))
	}

	watcher.seat = api.bind(watcher.registry, watcher.seatGlobal, api.seatIface, 1)
	if watcher.seat == 0 {
		return fail(errors.New("bind Wayland seat"))
	}
	if api.addListener(watcher.seat, waylandListenerAddress(waylandSeatListeners[:]), watcher.handle) != 0 {
		return fail(errors.New("listen to Wayland seat"))
	}
	watcher.manager = api.bind(watcher.registry, managerGlobal, watcher.protocol.manager, 1)
	if watcher.manager == 0 {
		return fail(errors.New("bind Wayland data-control manager"))
	}
	var deviceArgs [4]uintptr
	deviceArgs[0] = 0
	deviceArgs[1] = watcher.seat
	watcher.device = api.marshal(watcher.manager, 1, uintptr(unsafe.Pointer(watcher.protocol.device)), 1, 0, uintptr(unsafe.Pointer(&deviceArgs[0])))
	if watcher.device == 0 {
		return fail(errors.New("create Wayland data-control device"))
	}
	if api.addListener(watcher.device, waylandListenerAddress(waylandDeviceListeners[:]), watcher.handle) != 0 {
		return fail(errors.New("listen to Wayland data-control device"))
	}
	if api.roundtrip(watcher.display) < 0 {
		return fail(fmt.Errorf("initialize Wayland data-control device: %w", waylandDisplayError(api, watcher.display)))
	}

	go watcher.run()
	go func() {
		select {
		case <-ctx.Done():
			watcher.Close()
		case <-watcher.done:
		}
	}()
	return watcher, nil
}

func waylandDisplayError(api *waylandClientAPI, display uintptr) error {
	code := api.getError(display)
	if code == 0 {
		return errors.New("Wayland display protocol error")
	}
	return unix.Errno(code)
}

func (w *WaylandClipboard) setSelection(offer uintptr) {
	if w.currentOffer != 0 {
		w.destroyOffer(w.currentOffer)
	}
	w.currentOffer = offer
	var mimes []string
	if offer != 0 {
		if state := w.offers[offer]; state != nil {
			mimes = append([]string(nil), state.mimes...)
		}
	}
	w.mu.Lock()
	w.generation++
	w.mimes = mimes
	w.mu.Unlock()
	w.changes.Add(1)
}

func (w *WaylandClipboard) destroyOffer(proxy uintptr) {
	delete(w.offers, proxy)
	// offer.destroy is opcode 1; the marshal flag destroys the local proxy as well.
	w.api.marshal(proxy, 1, 0, 1, waylandMarshalDestroy, 0)
}

func (w *WaylandClipboard) run() {
	defer func() {
		w.api.disconnect(w.display)
		waylandWatchers.Delete(w.handle)
		close(w.done)
	}()
	fd := w.api.getFD(w.display)
	for {
		select {
		case request := <-w.receive:
			w.handleReceive(request)
			continue
		case request := <-w.selection:
			w.handleSetSelection(request)
			continue
		case <-w.stop:
			return
		default:
		}
		if w.api.flush(w.display) < 0 && w.api.getError(w.display) != 0 {
			return
		}
		if w.api.prepareRead(w.display) < 0 {
			if w.api.dispatchPending(w.display) < 0 && w.api.getError(w.display) != 0 {
				return
			}
			continue
		}
		pollFds := [1]unix.PollFd{{Fd: fd, Events: unix.POLLIN}}
		count, err := unix.Poll(pollFds[:], waylandPollTimeoutMillis)
		if err != nil {
			w.api.cancelRead(w.display)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return
		}
		if count > 0 && pollFds[0].Revents&unix.POLLIN != 0 {
			if w.api.readEvents(w.display) < 0 {
				// read_events consumes the prepared read whether it succeeds or fails.
				return
			}
			if w.api.dispatchPending(w.display) < 0 && w.api.getError(w.display) != 0 {
				return
			}
			continue
		}
		w.api.cancelRead(w.display)
		if count > 0 && pollFds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			return
		}
	}
}

func (w *WaylandClipboard) handleReceive(request waylandReceiveRequest) {
	if err := request.ctx.Err(); err != nil {
		request.respond(nil, err)
		return
	}
	w.mu.RLock()
	generation := w.generation
	w.mu.RUnlock()
	if request.revision != generation {
		request.respond(nil, ErrWaylandSelectionChanged)
		return
	}
	offer := w.offers[w.currentOffer]
	if offer == nil || !waylandOfferHasMIME(offer.mimes, request.mime) {
		request.respond(nil, ErrWaylandSelectionChanged)
		return
	}
	readFile, writeFile, err := os.Pipe()
	if err != nil {
		request.respond(nil, fmt.Errorf("create Wayland clipboard pipe: %w", err))
		return
	}
	// Pipe write ends must be blocking for the source application; Go opens
	// them non-blocking for its poller.
	if err := unix.SetNonblock(int(writeFile.Fd()), false); err != nil {
		readFile.Close()
		writeFile.Close()
		request.respond(nil, fmt.Errorf("configure Wayland clipboard pipe: %w", err))
		return
	}
	mimeBytes := append([]byte(request.mime), 0)
	var args [4]uintptr
	args[0] = uintptr(unsafe.Pointer(&mimeBytes[0]))
	args[1] = uintptr(writeFile.Fd())
	w.api.marshal(offer.proxy, 0, 0, 1, 0, uintptr(unsafe.Pointer(&args[0])))
	runtime.KeepAlive(mimeBytes)
	w.api.flush(w.display)
	writeFile.Close()
	if code := w.api.getError(w.display); code != 0 {
		readFile.Close()
		request.respond(nil, fmt.Errorf("request Wayland clipboard %s: %w", request.mime, unix.Errno(code)))
		return
	}
	request.respond(readFile, nil)
}

func (w *WaylandClipboard) handleSetSelection(request waylandSelectionRequest) {
	if len(request.mimes) == 0 {
		request.reply <- errors.New("no MIME types to offer on the Wayland clipboard")
		return
	}
	var sourceArgs [4]uintptr
	source := w.api.marshal(w.manager, 0, uintptr(unsafe.Pointer(w.protocol.source)), 1, 0, uintptr(unsafe.Pointer(&sourceArgs[0])))
	if source == 0 {
		request.reply <- errors.New("create Wayland clipboard data source")
		return
	}
	if w.api.addListener(source, waylandListenerAddress(waylandSourceListeners[:]), w.handle) != 0 {
		request.reply <- errors.New("listen to Wayland clipboard data source")
		return
	}
	data := make(map[string][]byte, len(request.mimes))
	for _, mime := range request.mimes {
		if payload, ok := request.data[mime]; ok {
			data[mime] = payload
		}
		mimeBytes := append([]byte(mime), 0)
		var args [4]uintptr
		args[0] = uintptr(unsafe.Pointer(&mimeBytes[0]))
		w.api.marshal(source, 0, 0, 1, 0, uintptr(unsafe.Pointer(&args[0])))
		runtime.KeepAlive(mimeBytes)
	}
	w.sources[source] = &waylandClipboardSource{data: data}
	var selectArgs [4]uintptr
	selectArgs[0] = source
	w.api.marshal(w.device, 0, 0, 1, 0, uintptr(unsafe.Pointer(&selectArgs[0])))
	runtime.KeepAlive(selectArgs)
	w.currentSource = source
	w.api.flush(w.display)
	if code := w.api.getError(w.display); code != 0 {
		request.reply <- fmt.Errorf("set Wayland clipboard selection: %w", unix.Errno(code))
		return
	}
	request.reply <- nil
}

// SetSelection makes this client own the Wayland selection, offering the
// given MIME types in preference order and serving each from data until
// another client replaces the selection. It fails when the compositor exposes
// no data-control protocol.
func (w *WaylandClipboard) SetSelection(ctx context.Context, mimes []string, data map[string][]byte) error {
	if w == nil {
		return ErrWaylandClipboardClosed
	}
	reply := make(chan error, 1)
	request := waylandSelectionRequest{mimes: append([]string(nil), mimes...), data: data, reply: reply}
	select {
	case w.selection <- request:
	case <-ctx.Done():
		return ctx.Err()
	case <-w.done:
		return ErrWaylandClipboardClosed
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-w.done:
		select {
		case err := <-reply:
			return err
		default:
			return ErrWaylandClipboardClosed
		}
	}
}

func waylandOfferHasMIME(mimes []string, wanted string) bool {
	for _, mime := range mimes {
		if mime == wanted {
			return true
		}
	}
	return false
}

// ChangeCount returns the number of selection notifications seen so far. It
// increments for the initial selection as well, so callers treat the value at
// startup as a baseline.
func (w *WaylandClipboard) ChangeCount() int {
	if w == nil {
		return 0
	}
	return int(w.changes.Load())
}

// Selection returns the current revision and MIME types. The revision is an
// opaque token passed to ReadMIME so data cannot be mixed across selections.
func (w *WaylandClipboard) Selection() (uint64, []string) {
	if w == nil {
		return 0, nil
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.generation, append([]string(nil), w.mimes...)
}

// ReadMIME transfers one MIME type from the selection revision. The returned
// bytes are owned by the caller.
func (w *WaylandClipboard) ReadMIME(ctx context.Context, revision uint64, mime string) ([]byte, error) {
	if w == nil {
		return nil, ErrWaylandClipboardClosed
	}
	reply := make(chan waylandReceiveResult, 1)
	request := waylandReceiveRequest{ctx: ctx, revision: revision, mime: mime, reply: reply}
	select {
	case w.receive <- request:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-w.done:
		return nil, ErrWaylandClipboardClosed
	}
	var file *os.File
	select {
	case result := <-reply:
		if result.err != nil {
			return nil, result.err
		}
		file = result.file
	case <-ctx.Done():
		drainWaylandReceiveReply(reply, w.done)
		return nil, ctx.Err()
	case <-w.done:
		drainWaylandReceiveReply(reply, w.done)
		return nil, ErrWaylandClipboardClosed
	}
	defer file.Close()
	type readResult struct {
		data []byte
		err  error
	}
	reads := make(chan readResult, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(file, waylandMaxReadBytes+1))
		reads <- readResult{data: data, err: err}
	}()
	select {
	case result := <-reads:
		if result.err != nil {
			return nil, fmt.Errorf("read Wayland clipboard %s: %w", mime, result.err)
		}
		if len(result.data) > waylandMaxReadBytes {
			return nil, fmt.Errorf("Wayland clipboard %s exceeds %d bytes", mime, waylandMaxReadBytes)
		}
		return result.data, nil
	case <-ctx.Done():
		file.Close()
		return nil, ctx.Err()
	}
}

func drainWaylandReceiveReply(reply <-chan waylandReceiveResult, done <-chan struct{}) {
	closeFile := func(result waylandReceiveResult) {
		if result.file != nil {
			result.file.Close()
		}
	}
	select {
	case result := <-reply:
		closeFile(result)
	case <-done:
		// The event loop has stopped; a reply may still have been queued just
		// before it closed done.
		select {
		case result := <-reply:
			closeFile(result)
		default:
		}
	}
}

// Close disconnects from the compositor; later calls do nothing.
func (w *WaylandClipboard) Close() {
	if w == nil {
		return
	}
	w.closeOnce.Do(func() {
		close(w.stop)
		<-w.done
	})
}
