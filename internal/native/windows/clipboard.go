//go:build windows

// Package windows holds the Win32 leaf bridges used by the Windows desktop
// build. It performs synchronous clipboard work the asynchronous NSGo
// clipboard API cannot guarantee for write-then-paste timing.
package windows

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	openClipboard      = user32.NewProc("OpenClipboard")
	closeClipboard     = user32.NewProc("CloseClipboard")
	emptyClipboard     = user32.NewProc("EmptyClipboard")
	getClipboardData   = user32.NewProc("GetClipboardData")
	setClipboardData   = user32.NewProc("SetClipboardData")
	registerFormatW    = user32.NewProc("RegisterClipboardFormatW")
	enumClipboard      = user32.NewProc("EnumClipboardFormats")
	getClipboardSerial = user32.NewProc("GetClipboardSequenceNumber")

	globalAlloc  = kernel32.NewProc("GlobalAlloc")
	globalLock   = kernel32.NewProc("GlobalLock")
	globalUnlock = kernel32.NewProc("GlobalUnlock")
	globalSize   = kernel32.NewProc("GlobalSize")
	globalFree   = kernel32.NewProc("GlobalFree")

	dragQueryFileW = shell32.NewProc("DragQueryFileW")

	multiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")

	htmlClipboardFormat = sync.OnceValue(func() uintptr { return clipboardFormat("HTML Format") })
	rtfClipboardFormat  = sync.OnceValue(func() uintptr { return clipboardFormat("Rich Text Format") })
	pngClipboardFormat  = sync.OnceValue(func() uintptr { return clipboardFormat("PNG") })
)

const (
	cfText        = 1
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDrop       = 15
	cfDIBV5       = 17

	gmemMoveable = 0x0002
	gmemZeroInit = 0x0040
)

// Reading is one clipboard snapshot copied into Go memory.
type Reading struct {
	Text  string
	HTML  string
	RTF   string
	PNG   []byte
	Files []string
}

// WriteContent is the content to place on the clipboard.
type WriteContent struct {
	Text     string
	HTML     string
	RTF      string
	ImagePNG []byte
	Files    []string
}

// PasteboardChangeCount returns the clipboard sequence number used for polling.
func PasteboardChangeCount() int {
	count, _, _ := getClipboardSerial.Call()
	return int(uint32(count))
}

func open() error {
	var last error
	for attempt := 0; attempt < 5; attempt++ {
		ok, _, err := openClipboard.Call(0)
		if ok != 0 {
			return nil
		}
		last = err
		time.Sleep(time.Duration(5+attempt*5) * time.Millisecond)
	}
	if last == nil {
		last = errors.New("clipboard is busy")
	}
	return fmt.Errorf("open clipboard: %w", last)
}

// withClipboardOpen runs fn while holding the Win32 clipboard open. Windows
// only lets the thread that called OpenClipboard close it again; if the
// goroutine moves to another OS thread in between (for example after a slow
// clipboard read lets the scheduler hand it to another M), CloseClipboard
// fails there and the clipboard stays locked for every application until this
// process exits. Keeping the goroutine on its OS thread guarantees both calls
// and every clipboard access fn performs run on the owner thread.
func withClipboardOpen(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := open(); err != nil {
		return err
	}
	defer closeClipboard.Call()
	return fn()
}

// ReadPasteboard snapshots every representation EcoPaste can store. Only the
// clipboard copy happens while the Win32 clipboard is open; decoding HTML and
// images runs afterwards so other applications are not blocked by the work.
func ReadPasteboard() (Reading, error) {
	var (
		out                                               Reading
		textRaw, ansiRaw, htmlRaw, rtfRaw, dibRaw, pngRaw []byte
		hasText, hasANSI, hasHTML, hasRTF, hasDIB, hasPNG bool
	)
	err := withClipboardOpen(func() error {
		textRaw, hasText = clipboardBytes(cfUnicodeText)
		if !hasText {
			ansiRaw, hasANSI = clipboardBytes(cfText)
		}
		if format := htmlClipboardFormat(); format != 0 {
			htmlRaw, hasHTML = clipboardBytes(format)
		}
		if format := rtfClipboardFormat(); format != 0 {
			rtfRaw, hasRTF = clipboardBytes(format)
		}
		if raw, ok := clipboardBytes(cfDIBV5); ok {
			dibRaw, hasDIB = raw, true
		} else if raw, ok := clipboardBytes(cfDIB); ok {
			dibRaw, hasDIB = raw, true
		}
		if format := pngClipboardFormat(); format != 0 {
			pngRaw, hasPNG = clipboardBytes(format)
		}
		if handle, _, _ := getClipboardData.Call(cfHDrop); handle != 0 {
			out.Files = readDropFiles(handle)
		}
		return nil
	})
	if err != nil {
		return Reading{}, err
	}
	if hasText {
		out.Text = decodeUTF16Z(textRaw)
	} else if hasANSI {
		out.Text = decodeANSI(ansiRaw)
	}
	if hasHTML {
		out.HTML = extractHTMLFragment(htmlRaw)
	}
	if hasRTF {
		out.RTF = string(trimNUL(rtfRaw))
	}
	if hasPNG {
		out.PNG = validatedPNG(pngRaw)
	}
	if len(out.PNG) == 0 && hasDIB {
		out.PNG, _ = dibToPNG(dibRaw)
	}
	if out.Text == "" && out.HTML == "" && out.RTF == "" && len(out.PNG) == 0 && len(out.Files) == 0 {
		return Reading{}, nil
	}
	return out, nil
}

// ReadPasteboardText reads only plain text without materializing rich text,
// image or file representations.
func ReadPasteboardText() (string, error) {
	var (
		textRaw, ansiRaw []byte
		hasText, hasANSI bool
	)
	err := withClipboardOpen(func() error {
		textRaw, hasText = clipboardBytes(cfUnicodeText)
		if !hasText {
			ansiRaw, hasANSI = clipboardBytes(cfText)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if hasText {
		return decodeUTF16Z(textRaw), nil
	}
	if hasANSI {
		return decodeANSI(ansiRaw), nil
	}
	return "", nil
}

// validatedPNG accepts apps that publish only the registered "PNG" format
// without CF_DIB, while rejecting truncated or unrelated bytes. Apps that
// publish both formats get the exact PNG bytes instead of a DIB re-encode.
func validatedPNG(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return nil
	}
	return data
}

// decodeANSI reads legacy CF_TEXT data using the system ANSI code page.
func decodeANSI(data []byte) string {
	if end := bytes.IndexByte(data, 0); end >= 0 {
		data = data[:end]
	}
	if len(data) == 0 {
		return ""
	}
	size, _, _ := multiByteToWideChar.Call(0, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, 0)
	if size == 0 {
		return ""
	}
	buffer := make([]uint16, int(size))
	written, _, _ := multiByteToWideChar.Call(0, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&buffer[0])), size)
	if written == 0 {
		return ""
	}
	return string(utf16.Decode(buffer[:written]))
}

func clipboardFormat(name string) uintptr {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	id, _, _ := registerFormatW.Call(uintptr(unsafe.Pointer(ptr)))
	return id
}

func clipboardView(format uintptr) ([]byte, uintptr, bool) {
	handle, _, _ := getClipboardData.Call(format)
	if handle == 0 {
		return nil, 0, false
	}
	size, _, _ := globalSize.Call(handle)
	if size == 0 {
		return nil, 0, false
	}
	ptr, _, _ := globalLock.Call(handle)
	if ptr == 0 {
		return nil, 0, false
	}
	return ptrBytes(ptr, int(size)), handle, true
}

func clipboardBytes(format uintptr) ([]byte, bool) {
	view, handle, ok := clipboardView(format)
	if !ok {
		return nil, false
	}
	defer globalUnlock.Call(handle)
	data := make([]byte, len(view))
	copy(data, view)
	return data, true
}

func ptrBytes(ptr uintptr, size int) []byte {
	p := *(*unsafe.Pointer)(unsafe.Pointer(&ptr))
	return unsafe.Slice((*byte)(p), size)
}

func trimNUL(data []byte) []byte {
	for len(data) > 0 && data[len(data)-1] == 0 {
		data = data[:len(data)-1]
	}
	return data
}

func decodeUTF16Z(raw []byte) string {
	if len(raw) < 2 {
		return ""
	}
	var out []byte
	reservedWide := false
	for i := 0; i+1 < len(raw); i += 2 {
		unit := binary.LittleEndian.Uint16(raw[i:])
		if unit == 0 {
			break
		}
		if out == nil {
			if unit < utf8.RuneSelf {
				out = make([]byte, 0, len(raw)/2)
			} else {
				out = make([]byte, 0, len(raw)+len(raw)/2)
				reservedWide = true
			}
		}
		if unit < utf8.RuneSelf {
			out = append(out, byte(unit))
			continue
		}
		if !reservedWide {
			if target := len(raw) + len(raw)/2; cap(out) < target {
				out = slices.Grow(out, target-len(out))
			}
			reservedWide = true
		}
		if unit < 0xD800 || unit >= 0xE000 {
			out = appendUTF8(out, rune(unit))
			continue
		}
		if unit < 0xDC00 && i+3 < len(raw) {
			low := binary.LittleEndian.Uint16(raw[i+2:])
			if low >= 0xDC00 && low < 0xE000 {
				out = appendUTF8(out, utf16.DecodeRune(rune(unit), rune(low)))
				i += 2
				continue
			}
		}
		out = appendUTF8(out, utf8.RuneError)
	}
	if len(out) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(out), len(out))
}

func appendUTF8(dst []byte, r rune) []byte {
	switch {
	case r < 0x80:
		return append(dst, byte(r))
	case r < 0x800:
		return append(dst, byte(0xC0|r>>6), byte(0x80|r&0x3F))
	case r < 0x10000:
		return append(dst, byte(0xE0|r>>12), byte(0x80|r>>6&0x3F), byte(0x80|r&0x3F))
	default:
		return append(dst, byte(0xF0|r>>18), byte(0x80|r>>12&0x3F), byte(0x80|r>>6&0x3F), byte(0x80|r&0x3F))
	}
}

func encodeUTF16Z(text string) []byte {
	if isASCII(text) {
		buf := make([]byte, len(text)*2+2)
		for index := 0; index < len(text); index++ {
			buf[index*2] = text[index]
		}
		return buf
	}
	buf := make([]byte, utf16EncodedSize(text)+2)
	putUTF16(buf, text)
	return buf
}

func isASCII(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// utf16EncodedSize reports the little-endian UTF-16 byte length without the
// terminator, matching utf16.Encode over the string's runes.
func utf16EncodedSize(text string) int {
	size := 0
	for _, r := range text {
		if r >= 0x10000 {
			size += 4
			continue
		}
		size += 2
	}
	return size
}

// putUTF16 writes text into dst as little-endian UTF-16, replacing invalid
// runes with U+FFFD the same way utf16.Encode does, and returns the written
// byte length.
func putUTF16(dst []byte, text string) int {
	offset := 0
	for _, r := range text {
		if r >= 0x10000 {
			r1, r2 := utf16.EncodeRune(r)
			binary.LittleEndian.PutUint16(dst[offset:], uint16(r1))
			binary.LittleEndian.PutUint16(dst[offset+2:], uint16(r2))
			offset += 4
			continue
		}
		binary.LittleEndian.PutUint16(dst[offset:], uint16(r))
		offset += 2
	}
	return offset
}

func readDropFiles(handle uintptr) []string {
	count, _, _ := dragQueryFileW.Call(handle, ^uintptr(0), 0, 0)
	if count == 0 {
		return nil
	}
	paths := make([]string, 0, count)
	var buf []uint16
	for i := uintptr(0); i < count; i++ {
		length, _, _ := dragQueryFileW.Call(handle, i, 0, 0)
		if length == 0 {
			continue
		}
		if cap(buf) < int(length)+1 {
			buf = make([]uint16, length+1)
		} else {
			buf = buf[:length+1]
		}
		copied, _, _ := dragQueryFileW.Call(handle, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if copied == 0 {
			continue
		}
		paths = append(paths, syscall.UTF16ToString(buf[:copied]))
	}
	return paths
}

// WritePasteboard replaces the clipboard with content.
func WritePasteboard(content WriteContent) error {
	type pending struct {
		format uintptr
		handle uintptr
	}
	var entries []pending
	freePending := func() {
		for _, entry := range entries {
			if entry.handle != 0 {
				globalFree.Call(entry.handle)
			}
		}
		entries = nil
	}
	defer freePending()

	add := func(format uintptr, data []byte) error {
		if format == 0 {
			return errors.New("clipboard format is unavailable")
		}
		size := max(1, len(data))
		handle, _, err := globalAlloc.Call(gmemMoveable|gmemZeroInit, uintptr(size))
		if handle == 0 {
			return fmt.Errorf("allocate clipboard buffer: %w", err)
		}
		if len(data) > 0 {
			ptr, _, err := globalLock.Call(handle)
			if ptr == 0 {
				globalFree.Call(handle)
				return fmt.Errorf("lock clipboard buffer: %w", err)
			}
			copy(ptrBytes(ptr, len(data)), data)
			globalUnlock.Call(handle)
		}
		entries = append(entries, pending{format, handle})
		return nil
	}

	switch {
	case len(content.Files) > 0:
		if err := add(cfHDrop, encodeDropFiles(content.Files)); err != nil {
			return err
		}
	case len(content.ImagePNG) > 0:
		dib, err := pngToDIB(content.ImagePNG)
		if err != nil {
			return err
		}
		if err := add(cfDIB, dib); err != nil {
			return err
		}
		if format := pngClipboardFormat(); format != 0 {
			_ = add(format, content.ImagePNG)
		}
	default:
		if content.Text == "" && content.HTML == "" && content.RTF == "" {
			return nil
		}
		if err := add(cfUnicodeText, encodeUTF16Z(content.Text)); err != nil {
			return err
		}
		if content.HTML != "" {
			if format := htmlClipboardFormat(); format != 0 {
				if err := add(format, []byte(wrapHTML(content.HTML))); err != nil {
					return err
				}
			}
		}
		if content.RTF != "" {
			if format := rtfClipboardFormat(); format != 0 {
				if err := add(format, append([]byte(content.RTF), 0)); err != nil {
					return err
				}
			}
		}
	}

	if err := withClipboardOpen(func() error {
		if ok, _, err := emptyClipboard.Call(); ok == 0 {
			return fmt.Errorf("empty clipboard: %w", err)
		}
		for i := range entries {
			ok, _, err := setClipboardData.Call(entries[i].format, entries[i].handle)
			if ok == 0 {
				return fmt.Errorf("set clipboard data: %w", err)
			}
			// Ownership moved to the system; do not free this handle.
			entries[i].handle = 0
		}
		return nil
	}); err != nil {
		return err
	}
	if len(entries) == 0 {
		return i18n.Error(i18n.ErrorPasteboardTextWrite)
	}
	return nil
}

func encodeDropFiles(files []string) []byte {
	size := 22
	for _, path := range files {
		size += utf16EncodedSize(path) + 2
	}
	buf := make([]byte, size)
	binary.LittleEndian.PutUint32(buf[0:4], 20)
	binary.LittleEndian.PutUint32(buf[12:16], 0)
	binary.LittleEndian.PutUint32(buf[16:20], 1)
	offset := 20
	for _, path := range files {
		offset += putUTF16(buf[offset:], path) + 2
	}
	return buf
}
