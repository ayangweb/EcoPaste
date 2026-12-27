//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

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
