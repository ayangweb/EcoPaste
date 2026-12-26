//go:build linux

package linux

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	RichClipboardTimeout    = 600 * time.Millisecond
	maxRichClipboardBytes   = 16 << 20
	richClipboardPollPeriod = 2 * time.Millisecond
	richClipboardCloseWait  = 200 * time.Millisecond
	clipboardPropertyName   = "ECOPASTE_RICHTEXT"
)

var errSelectionTimeout = errors.New("timed out waiting for X11 selection")

// RichText is the formatted text read from the X11 CLIPBOARD selection.
type RichText struct {
	HTML string
	RTF  string
}

// RichClipboard owns the X11 CLIPBOARD selection for one rich-text write.
// NSGo's GDK clipboard API only writes plain text and images, so rich text is
// served from a dedicated X connection until another client takes ownership.
type RichClipboard struct {
	conn      *xgb.Conn
	window    xproto.Window
	selection xproto.Atom
	targets   xproto.Atom
	utf8      xproto.Atom
	str       xproto.Atom
	plainUTF8 xproto.Atom
	plain     xproto.Atom
	htmlAtom  xproto.Atom
	rtfAtom   xproto.Atom
	html      string
	rtf       string
	text      string
	closed    chan struct{}
	done      chan struct{}
	once      sync.Once
}

// WriteRichClipboard takes ownership of CLIPBOARD and serves plain text,
// HTML and RTF targets. HTML and RTF use raw UTF-8/ASCII bytes as Linux
// applications expect for text/html and text/rtf.
func WriteRichClipboard(html, rtf, text string) (*RichClipboard, error) {
	if html == "" && rtf == "" {
		return nil, errors.New("no rich text to write")
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("connect X display: %w", err)
	}
	_, window, err := newClipboardWindow(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	intern := func(name string) (xproto.Atom, error) {
		reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, fmt.Errorf("intern %s: %w", name, err)
		}
		return reply.Atom, nil
	}
	writer := &RichClipboard{
		conn: conn, window: window, html: html, rtf: rtf, text: text,
		closed: make(chan struct{}), done: make(chan struct{}),
	}
	atoms := []struct {
		name   string
		target *xproto.Atom
	}{
		{"CLIPBOARD", &writer.selection},
		{"TARGETS", &writer.targets},
		{"UTF8_STRING", &writer.utf8},
		{"STRING", &writer.str},
		{"text/plain;charset=utf-8", &writer.plainUTF8},
		{"text/plain", &writer.plain},
		{"text/html", &writer.htmlAtom},
		{"text/rtf", &writer.rtfAtom},
	}
	for _, atom := range atoms {
		value, err := intern(atom.name)
		if err != nil {
			conn.Close()
			return nil, err
		}
		*atom.target = value
	}
	if err := xproto.SetSelectionOwnerChecked(conn, window, writer.selection, xproto.TimeCurrentTime).Check(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("claim CLIPBOARD selection: %w", err)
	}
	owner, err := xproto.GetSelectionOwner(conn, writer.selection).Reply()
	if err != nil || owner == nil || owner.Owner != window {
		conn.Close()
		if err == nil {
			err = errors.New("CLIPBOARD owner was not assigned")
		}
		return nil, fmt.Errorf("claim CLIPBOARD selection: %w", err)
	}
	go writer.serve()
	return writer, nil
}

// Close relinquishes the selection and stops serving requests.
func (r *RichClipboard) Close() {
	if r == nil {
		return
	}
	r.once.Do(func() {
		close(r.closed)
		_ = xproto.DestroyWindow(r.conn, r.window).Check()
		r.conn.Close()
	})
	timer := time.NewTimer(richClipboardCloseWait)
	defer timer.Stop()
	select {
	case <-r.done:
	case <-timer.C:
	}
}

func (r *RichClipboard) serve() {
	defer close(r.done)
	ticker := time.NewTicker(richClipboardPollPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-r.closed:
			return
		default:
		}
		event, err := r.conn.PollForEvent()
		if err != nil {
			return
		}
		if event != nil {
			switch value := event.(type) {
			case xproto.SelectionRequestEvent:
				r.answer(value)
			case *xproto.SelectionRequestEvent:
				r.answer(*value)
			case xproto.SelectionClearEvent:
				if value.Selection == r.selection && value.Owner == r.window {
					return
				}
			case *xproto.SelectionClearEvent:
				if value.Selection == r.selection && value.Owner == r.window {
					return
				}
			}
			continue
		}
		select {
		case <-r.closed:
			return
		case <-ticker.C:
		}
	}
}

func (r *RichClipboard) answer(event xproto.SelectionRequestEvent) {
	if event.Requestor == 0 || event.Selection != r.selection {
		return
	}
	property := event.Property
	if property == xproto.AtomNone {
		property = event.Target
	}
	served := true
	switch {
	case event.Target == r.targets:
		targets := r.offeredTargets()
		data := make([]byte, len(targets)*4)
		for index, atom := range targets {
			xgb.Put32(data[index*4:], uint32(atom))
		}
		xproto.ChangeProperty(r.conn, xproto.PropModeReplace, event.Requestor, property, xproto.AtomAtom, 32, uint32(len(targets)), data)
	case event.Target == r.htmlAtom && r.html != "":
		setClipboardProperty(r.conn, event.Requestor, property, r.htmlAtom, []byte(r.html))
	case event.Target == r.rtfAtom && r.rtf != "":
		setClipboardProperty(r.conn, event.Requestor, property, r.rtfAtom, []byte(r.rtf))
	case event.Target == r.utf8 || event.Target == r.plainUTF8 || event.Target == r.plain || event.Target == r.str:
		setClipboardProperty(r.conn, event.Requestor, property, event.Target, []byte(r.text))
	default:
		served = false
	}
	if !served {
		property = xproto.AtomNone
	}
	notify := xproto.SelectionNotifyEvent{
		Time:      event.Time,
		Requestor: event.Requestor,
		Selection: event.Selection,
		Target:    event.Target,
		Property:  property,
	}
	_ = xproto.SendEvent(r.conn, false, event.Requestor, 0, string(notify.Bytes())).Check()
}

func (r *RichClipboard) offeredTargets() []xproto.Atom {
	targets := []xproto.Atom{r.targets}
	if r.html != "" {
		targets = append(targets, r.htmlAtom)
	}
	if r.rtf != "" {
		targets = append(targets, r.rtfAtom)
	}
	return append(targets, r.utf8, r.plainUTF8, r.str, r.plain)
}

func setClipboardProperty(conn *xgb.Conn, window xproto.Window, property, propertyType xproto.Atom, data []byte) {
	xproto.ChangeProperty(conn, xproto.PropModeReplace, window, property, propertyType, 8, uint32(len(data)), data)
}

// ReadRichClipboard reads text/html or text/rtf from the X11 CLIPBOARD
// selection. It returns an empty RichText when the clipboard carries neither.
// The caller keeps plain text and images on GDK's clipboard path.
func ReadRichClipboard(timeout time.Duration) (RichText, error) {
	return readRichClipboard(timeout, false)
}

// ReadRichClipboardAll reads every rich text target (text/html and text/rtf)
// offered on the X11 CLIPBOARD selection. It is used when all clipboard
// formats should be kept instead of stopping at the first one.
func ReadRichClipboardAll(timeout time.Duration) (RichText, error) {
	return readRichClipboard(timeout, true)
}

func readRichClipboard(timeout time.Duration, all bool) (RichText, error) {
	if timeout <= 0 {
		timeout = RichClipboardTimeout
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return RichText{}, fmt.Errorf("connect X display: %w", err)
	}
	defer conn.Close()
	_, window, err := newClipboardWindow(conn)
	if err != nil {
		return RichText{}, err
	}
	intern := func(name string) (xproto.Atom, error) {
		reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, fmt.Errorf("intern %s: %w", name, err)
		}
		return reply.Atom, nil
	}
	selection, err := intern("CLIPBOARD")
	if err != nil {
		return RichText{}, err
	}
	owner, err := xproto.GetSelectionOwner(conn, selection).Reply()
	if err != nil {
		return RichText{}, fmt.Errorf("query CLIPBOARD owner: %w", err)
	}
	if owner == nil || owner.Owner == 0 {
		return RichText{}, nil
	}
	targetsAtom, err := intern("TARGETS")
	if err != nil {
		return RichText{}, err
	}
	property, err := intern(clipboardPropertyName)
	if err != nil {
		return RichText{}, err
	}
	htmlAtoms, err := internAll(conn, "text/html", "text/html;charset=utf-8")
	if err != nil {
		return RichText{}, err
	}
	rtfAtoms, err := internAll(conn, "text/rtf", "application/rtf")
	if err != nil {
		return RichText{}, err
	}
	deadline := time.Now().Add(timeout)
	offeredData, offeredType, ok, err := requestClipboardTarget(conn, window, selection, targetsAtom, property, deadline)
	if err != nil {
		return RichText{}, err
	}
	if !ok || offeredType != xproto.AtomAtom {
		return RichText{}, nil
	}
	offered := make(map[xproto.Atom]bool)
	for _, atom := range uint32List(offeredData) {
		offered[xproto.Atom(atom)] = true
	}
	if !all {
		if target := selectRichTarget(offered, htmlAtoms); target != 0 {
			data, _, ok, err := requestClipboardTarget(conn, window, selection, target, property, deadline)
			if err != nil {
				return RichText{}, err
			}
			if ok {
				if html := normalizeRichText(data); strings.TrimSpace(html) != "" {
					return RichText{HTML: html}, nil
				}
			}
		}
		if target := selectRichTarget(offered, rtfAtoms); target != 0 {
			data, _, ok, err := requestClipboardTarget(conn, window, selection, target, property, deadline)
			if err != nil {
				return RichText{}, err
			}
			if ok {
				if rtf := normalizeRichText(data); strings.TrimSpace(rtf) != "" {
					return RichText{RTF: rtf}, nil
				}
			}
		}
		return RichText{}, nil
	}
	var result RichText
	var firstErr error
	if target := selectRichTarget(offered, htmlAtoms); target != 0 {
		data, _, ok, err := requestClipboardTarget(conn, window, selection, target, property, deadline)
		switch {
		case err != nil:
			firstErr = err
		case ok:
			result.HTML = trimmedRichText(data)
		}
	}
	if target := selectRichTarget(offered, rtfAtoms); target != 0 {
		data, _, ok, err := requestClipboardTarget(conn, window, selection, target, property, deadline)
		switch {
		case err != nil:
			if firstErr == nil {
				firstErr = err
			}
		case ok:
			result.RTF = trimmedRichText(data)
		}
	}
	if result.HTML == "" && result.RTF == "" && firstErr != nil {
		return RichText{}, firstErr
	}
	return result, nil
}

func trimmedRichText(data []byte) string {
	text := normalizeRichText(data)
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return text
}

func internAll(conn *xgb.Conn, names ...string) ([]xproto.Atom, error) {
	atoms := make([]xproto.Atom, len(names))
	for index, name := range names {
		reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return nil, fmt.Errorf("intern %s: %w", name, err)
		}
		atoms[index] = reply.Atom
	}
	return atoms, nil
}

func selectRichTarget(offered map[xproto.Atom]bool, candidates []xproto.Atom) xproto.Atom {
	for _, atom := range candidates {
		if offered[atom] {
			return atom
		}
	}
	return 0
}

func requestClipboardTarget(conn *xgb.Conn, window xproto.Window, selection, target, property xproto.Atom, deadline time.Time) ([]byte, xproto.Atom, bool, error) {
	_ = xproto.DeletePropertyChecked(conn, window, property).Check()
	if err := xproto.ConvertSelectionChecked(conn, window, selection, target, property, xproto.TimeCurrentTime).Check(); err != nil {
		return nil, 0, false, fmt.Errorf("request clipboard target: %w", err)
	}
	for {
		event, err := conn.PollForEvent()
		if err != nil {
			return nil, 0, false, err
		}
		if event != nil {
			var notify *xproto.SelectionNotifyEvent
			switch value := event.(type) {
			case xproto.SelectionNotifyEvent:
				notify = &value
			case *xproto.SelectionNotifyEvent:
				notify = value
			}
			if notify == nil || notify.Requestor != window || notify.Selection != selection || notify.Target != target {
				continue
			}
			if notify.Property == xproto.AtomNone {
				return nil, 0, false, nil
			}
			reply, err := xproto.GetProperty(conn, true, window, notify.Property, xproto.AtomAny, 0, maxRichClipboardBytes/4).Reply()
			if err != nil {
				return nil, 0, false, fmt.Errorf("read clipboard target: %w", err)
			}
			if reply == nil || reply.Format == 0 || reply.BytesAfter != 0 || len(reply.Value) > maxRichClipboardBytes {
				return nil, 0, false, nil
			}
			return reply.Value, reply.Type, true, nil
		}
		if time.Now().After(deadline) {
			return nil, 0, false, errSelectionTimeout
		}
		time.Sleep(time.Millisecond)
	}
}

func normalizeRichText(data []byte) string {
	value := strings.TrimRight(string(data), "\x00")
	return strings.TrimPrefix(value, "\ufeff")
}

func newClipboardWindow(conn *xgb.Conn) (xproto.Window, xproto.Window, error) {
	setup := xproto.Setup(conn)
	if len(setup.Roots) == 0 {
		return 0, 0, errors.New("X display has no screen")
	}
	root := setup.DefaultScreen(conn).Root
	window, err := xproto.NewWindowId(conn)
	if err != nil {
		return 0, 0, fmt.Errorf("allocate X window: %w", err)
	}
	if err := xproto.CreateWindowChecked(conn, 0, window, root, 0, 0, 1, 1, 0, xproto.WindowClassInputOutput, 0, 0, nil).Check(); err != nil {
		return 0, 0, fmt.Errorf("create clipboard window: %w", err)
	}
	return root, window, nil
}
