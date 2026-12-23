//go:build linux

package linux

import (
	"strings"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// X11ClipboardData holds the clipboard representations read from the X11
// CLIPBOARD selection. Wayland sessions with XWayland expose the compositor
// clipboard through this selection, which lets GNOME keep background capture
// when it does not implement the data-control protocol.
type X11ClipboardData struct {
	URIList string
	PNG     []byte
	Text    string
	HTML    string
	RTF     string
}

// ReadX11Clipboard queries the X11 CLIPBOARD selection and reads the common
// text, file, image and rich-text targets. Missing targets are skipped; a
// clipboard with no supported target returns empty data and no error.
func ReadX11Clipboard(timeout time.Duration) (X11ClipboardData, error) {
	if timeout <= 0 {
		timeout = RichClipboardTimeout
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return X11ClipboardData{}, err
	}
	defer conn.Close()
	_, window, err := newClipboardWindow(conn)
	if err != nil {
		return X11ClipboardData{}, err
	}
	intern := func(name string) (xproto.Atom, error) {
		reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, err
		}
		return reply.Atom, nil
	}
	selection, err := intern("CLIPBOARD")
	if err != nil {
		return X11ClipboardData{}, err
	}
	owner, err := xproto.GetSelectionOwner(conn, selection).Reply()
	if err != nil {
		return X11ClipboardData{}, err
	}
	if owner == nil || owner.Owner == 0 {
		return X11ClipboardData{}, nil
	}
	targetsAtom, err := intern("TARGETS")
	if err != nil {
		return X11ClipboardData{}, err
	}
	property, err := intern(clipboardPropertyName)
	if err != nil {
		return X11ClipboardData{}, err
	}
	atoms := map[string]xproto.Atom{}
	for _, name := range []string{
		"text/uri-list",
		"image/png",
		"UTF8_STRING",
		"text/plain;charset=utf-8",
		"text/plain",
		"STRING",
		"TEXT",
		"text/html",
		"text/html;charset=utf-8",
		"text/rtf",
		"application/rtf",
	} {
		atom, err := intern(name)
		if err != nil {
			return X11ClipboardData{}, err
		}
		atoms[name] = atom
	}
	deadline := time.Now().Add(timeout)
	offeredData, offeredType, ok, err := requestClipboardTarget(conn, window, selection, targetsAtom, property, deadline)
	if err != nil || !ok || offeredType != xproto.AtomAtom {
		return X11ClipboardData{}, err
	}
	offered := make(map[xproto.Atom]bool)
	for _, atom := range uint32List(offeredData) {
		offered[xproto.Atom(atom)] = true
	}
	pick := func(names ...string) (xproto.Atom, bool) {
		for _, name := range names {
			if atom := atoms[name]; offered[atom] {
				return atom, true
			}
		}
		return 0, false
	}
	read := func(target xproto.Atom) ([]byte, bool, error) {
		data, _, ok, err := requestClipboardTarget(conn, window, selection, target, property, deadline)
		return data, ok, err
	}

	var data X11ClipboardData
	if target, ok := pick("text/uri-list"); ok {
		raw, readOK, err := read(target)
		if err != nil {
			return X11ClipboardData{}, err
		}
		if readOK {
			data.URIList = strings.TrimRight(string(raw), "\x00")
		}
	}
	if target, ok := pick("image/png"); ok {
		raw, readOK, err := read(target)
		if err != nil {
			return X11ClipboardData{}, err
		}
		if readOK {
			data.PNG = raw
		}
	}
	if target, ok := pick("UTF8_STRING", "text/plain;charset=utf-8", "text/plain", "STRING", "TEXT"); ok {
		raw, readOK, err := read(target)
		if err != nil {
			return X11ClipboardData{}, err
		}
		if readOK {
			data.Text = strings.TrimRight(string(raw), "\x00")
		}
	}
	if data.Text == "" {
		return data, nil
	}
	if target, ok := pick("text/html", "text/html;charset=utf-8"); ok {
		if raw, readOK, err := read(target); err == nil && readOK {
			if html := normalizeRichText(raw); strings.TrimSpace(html) != "" {
				data.HTML = html
			}
		}
	}
	if target, ok := pick("text/rtf", "application/rtf"); ok {
		if raw, readOK, err := read(target); err == nil && readOK {
			if rtf := normalizeRichText(raw); strings.TrimSpace(rtf) != "" {
				data.RTF = rtf
			}
		}
	}
	return data, nil
}
