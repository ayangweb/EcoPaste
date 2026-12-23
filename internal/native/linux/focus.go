//go:build linux

package linux

import (
	"fmt"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// FocusPreviousApp moves X input focus to the topmost managed window that does
// not belong to EcoPaste. Xfce returns focus to the desktop when the history
// panel is hidden, so a paste keystroke needs the previous application
// explicitly focused first.
func FocusPreviousApp() error {
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("connect X display: %w", err)
	}
	defer conn.Close()
	setup := xproto.Setup(conn)
	if len(setup.Roots) == 0 {
		return fmt.Errorf("X display has no screen")
	}
	root := setup.DefaultScreen(conn).Root
	windows, err := windowIDProperty(conn, root, "_NET_CLIENT_LIST_STACKING")
	if err != nil {
		return err
	}
	for index := len(windows) - 1; index >= 0; index-- {
		window := xproto.Window(windows[index])
		if window == 0 || window == root {
			continue
		}
		if pid, ok := cardinalProperty(conn, window, "_NET_WM_PID"); ok && int(pid) == os.Getpid() {
			continue
		}
		if !focusableWindow(conn, window) {
			continue
		}
		if err := xproto.SetInputFocusChecked(conn, xproto.InputFocusParent, window, 0).Check(); err != nil {
			continue
		}
		return nil
	}
	return fmt.Errorf("no previous application window found")
}

func focusableWindow(conn *xgb.Conn, window xproto.Window) bool {
	attributes, err := xproto.GetWindowAttributes(conn, window).Reply()
	if err != nil || attributes.MapState == xproto.MapStateUnmapped {
		return false
	}
	types, err := atomProperty(conn, window, "_NET_WM_WINDOW_TYPE")
	if err != nil {
		return false
	}
	if len(types) > 0 {
		allowed := false
		for _, atom := range types {
			name, err := atomName(conn, xproto.Atom(atom))
			if err != nil {
				continue
			}
			switch name {
			case "_NET_WM_WINDOW_TYPE_NORMAL", "_NET_WM_WINDOW_TYPE_DIALOG", "_NET_WM_WINDOW_TYPE_UTILITY":
				allowed = true
			}
		}
		if !allowed {
			return false
		}
	}
	states, err := atomProperty(conn, window, "_NET_WM_STATE")
	if err == nil {
		for _, atom := range states {
			name, err := atomName(conn, xproto.Atom(atom))
			if err == nil && (name == "_NET_WM_STATE_HIDDEN" || name == "_NET_WM_STATE_SKIP_TASKBAR") {
				return false
			}
		}
	}
	return true
}

func windowIDProperty(conn *xgb.Conn, window xproto.Window, name string) ([]uint32, error) {
	reply, err := property(conn, window, name)
	if err != nil {
		return nil, err
	}
	if reply == nil || reply.Format != 32 || reply.Type != xproto.AtomWindow {
		return nil, fmt.Errorf("property %s is not a window list", name)
	}
	return uint32List(reply.Value), nil
}

func atomProperty(conn *xgb.Conn, window xproto.Window, name string) ([]uint32, error) {
	reply, err := property(conn, window, name)
	if err != nil {
		return nil, err
	}
	if reply == nil || reply.Format != 32 || reply.Type != xproto.AtomAtom {
		return nil, fmt.Errorf("property %s is not an atom list", name)
	}
	return uint32List(reply.Value), nil
}

func cardinalProperty(conn *xgb.Conn, window xproto.Window, name string) (uint32, bool) {
	reply, err := property(conn, window, name)
	if err != nil || reply == nil || reply.Format != 32 || len(reply.Value) < 4 {
		return 0, false
	}
	return xgb.Get32(reply.Value), true
}

func property(conn *xgb.Conn, window xproto.Window, name string) (*xproto.GetPropertyReply, error) {
	atom, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		return nil, fmt.Errorf("intern %s: %w", name, err)
	}
	reply, err := xproto.GetProperty(conn, false, window, atom.Atom, xproto.AtomAny, 0, 1024).Reply()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return reply, nil
}

func atomName(conn *xgb.Conn, atom xproto.Atom) (string, error) {
	reply, err := xproto.GetAtomName(conn, atom).Reply()
	if err != nil {
		return "", err
	}
	return reply.Name, nil
}

func uint32List(value []byte) []uint32 {
	list := make([]uint32, 0, len(value)/4)
	for offset := 0; offset+4 <= len(value); offset += 4 {
		list = append(list, xgb.Get32(value[offset:]))
	}
	return list
}
