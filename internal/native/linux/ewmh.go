//go:build linux

package linux

import (
	"fmt"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// SkipTaskbar asks the X11 window manager to leave window out of the taskbar
// and pager. NSGo's SetSkipTaskbar only reaches ordinary windows, while the
// clipboard panel is a managed panel; the EWMH state it would set is sent here
// directly. The state is forgotten when a window is withdrawn, so callers
// apply it again after every show.
func SkipTaskbar(window xproto.Window) error {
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
	intern := func(name string) (xproto.Atom, error) {
		reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, err
		}
		return reply.Atom, nil
	}
	state, err := intern("_NET_WM_STATE")
	if err != nil {
		return fmt.Errorf("intern _NET_WM_STATE: %w", err)
	}
	skipTaskbar, err := intern("_NET_WM_STATE_SKIP_TASKBAR")
	if err != nil {
		return fmt.Errorf("intern _NET_WM_STATE_SKIP_TASKBAR: %w", err)
	}
	skipPager, err := intern("_NET_WM_STATE_SKIP_PAGER")
	if err != nil {
		return fmt.Errorf("intern _NET_WM_STATE_SKIP_PAGER: %w", err)
	}
	event := xproto.ClientMessageEvent{
		Format: 32,
		Window: window,
		Type:   state,
		// Action 1 adds the two properties; source 1 marks a normal app request.
		Data: xproto.ClientMessageDataUnionData32New([]uint32{1, uint32(skipTaskbar), uint32(skipPager), 1, 0}),
	}
	mask := uint32(xproto.EventMaskSubstructureRedirect | xproto.EventMaskSubstructureNotify)
	if err := xproto.SendEventChecked(conn, false, root, mask, string(event.Bytes())).Check(); err != nil {
		return fmt.Errorf("send _NET_WM_STATE: %w", err)
	}
	return nil
}
