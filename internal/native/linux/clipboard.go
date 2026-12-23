//go:build linux

package linux

import (
	"context"
	"fmt"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
)

// SelectionWatcher follows X11 CLIPBOARD ownership changes through XFixes.
// It only counts changes; reading the clipboard stays with the caller.
type SelectionWatcher struct {
	conn  *xgb.Conn
	mu    sync.Mutex
	count int
	done  chan struct{}
	once  sync.Once
}

// NewSelectionWatcher connects to the X display named by DISPLAY and starts
// receiving XFixes selection notifications for CLIPBOARD. Closing ctx closes
// the X connection and stops the watcher.
func NewSelectionWatcher(ctx context.Context) (*SelectionWatcher, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("connect X display: %w", err)
	}
	xfixes.Init(conn)
	if _, err := xfixes.QueryVersion(conn, 5, 0).Reply(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("query XFixes version: %w", err)
	}
	setup := xproto.Setup(conn)
	if len(setup.Roots) == 0 {
		conn.Close()
		return nil, fmt.Errorf("X display has no screen")
	}
	root := setup.DefaultScreen(conn).Root
	window, err := xproto.NewWindowId(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("allocate X window: %w", err)
	}
	if err := xproto.CreateWindowChecked(conn, 0, window, root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, 0, nil).Check(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("create X selection window: %w", err)
	}
	selection, err := xproto.InternAtom(conn, false, uint16(len("CLIPBOARD")), "CLIPBOARD").Reply()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("intern CLIPBOARD atom: %w", err)
	}
	const mask = xfixes.SelectionEventMaskSetSelectionOwner |
		xfixes.SelectionEventMaskSelectionWindowDestroy |
		xfixes.SelectionEventMaskSelectionClientClose
	if err := xfixes.SelectSelectionInputChecked(conn, window, selection.Atom, mask).Check(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("select XFixes clipboard notifications: %w", err)
	}
	watcher := &SelectionWatcher{conn: conn, done: make(chan struct{})}
	go watcher.readEvents()
	go func() {
		select {
		case <-ctx.Done():
			watcher.Close()
		case <-watcher.done:
		}
	}()
	return watcher, nil
}

func (w *SelectionWatcher) readEvents() {
	defer close(w.done)
	for {
		event, err := w.conn.WaitForEvent()
		if err != nil {
			return
		}
		switch event.(type) {
		case xfixes.SelectionNotifyEvent, *xfixes.SelectionNotifyEvent:
			w.mu.Lock()
			w.count++
			w.mu.Unlock()
		}
	}
}

// ChangeCount returns the number of selection changes seen so far. It wraps
// only after int overflow and is meant for equality comparisons.
func (w *SelectionWatcher) ChangeCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.count
}

// Close disconnects the X connection; later calls do nothing.
func (w *SelectionWatcher) Close() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		w.conn.Close()
	})
}
