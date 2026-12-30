//go:build darwin

package macos

import (
	"net/url"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// Pasteboard types EcoPaste reads and writes.
const (
	TypeString  = "public.utf8-plain-text"
	TypeHTML    = "public.html"
	TypeRTF     = "public.rtf"
	TypeURL     = "public.url"
	TypePNG     = "public.png"
	TypeTIFF    = "public.tiff"
	TypeFileURL = "public.file-url"

	typeWebURLsWithTitles = "WebURLsWithTitlesPboardType"
	typeAppleURL          = "Apple URL pasteboard type"
)

// Reading is everything one pasteboard snapshot can provide.
type Reading struct {
	Text  string
	HTML  string
	RTF   string
	PNG   []byte
	Files []string
}

// AppInfo identifies the application that put content on the pasteboard.
type AppInfo struct {
	BundleID string
	Name     string
}

func generalPasteboard() objc.ID {
	return objc.ID(class("NSPasteboard")).Send(sel("generalPasteboard"))
}

// PasteboardChangeCount returns the system pasteboard's change counter.
func PasteboardChangeCount() int {
	var count int
	apple.WithAutoreleasePool(func() {
		count = send[int](generalPasteboard(), sel("changeCount"))
	})
	return count
}

// ReadPasteboard reads every representation EcoPaste can store.
func ReadPasteboard() (Reading, error) {
	var r Reading
	// The watcher runs off the AppKit thread. All returned data is copied
	// into Go memory before the native snapshot's temporary objects drain.
	apple.WithAutoreleasePool(func() {
		r = readBoard(generalPasteboard())
	})
	if r.Text == "" && r.HTML == "" && r.RTF == "" && len(r.PNG) == 0 && len(r.Files) == 0 {
		return Reading{}, nil
	}
	return r, nil
}

// readBoard snapshots one pasteboard, so capture and drag round-trip tests read
// the exact same representations.
func readBoard(p objc.ID) Reading {
	var r Reading
	r.Text = boardString(p, TypeString)
	r.HTML = boardString(p, TypeHTML)
	r.RTF = boardString(p, TypeRTF)
	r.PNG = boardData(p, TypePNG)
	if len(r.PNG) == 0 {
		r.PNG = tiffToPNG(boardData(p, TypeTIFF))
	}
	r.Files = boardFiles(p)
	if r.Text == "" && len(r.PNG) == 0 && len(r.Files) == 0 {
		r.Text = boardURLText(p)
	}
	return r
}

// FrontmostApp reports the application that was active when the
// pasteboard changed, which is normally the copy's source.
func FrontmostApp() AppInfo {
	var result AppInfo
	apple.WithAutoreleasePool(func() {
		workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
		app := workspace.Send(sel("frontmostApplication"))
		if app != 0 {
			result = AppInfo{
				BundleID: goString(app.Send(sel("bundleIdentifier"))),
				Name:     goString(app.Send(sel("localizedName"))),
			}
		}
	})
	return result
}

// CopyText replaces the pasteboard with plain text and reports whether the
// write succeeded. Pasteboard access is kept on the main thread.
func CopyText(text string) bool {
	var written bool
	onMain(func() {
		apple.WithAutoreleasePool(func() {
			pasteboard := generalPasteboard()
			pasteboard.Send(sel("clearContents"))
			written = pasteboard.Send(sel("setString:forType:"), nsString(text), nsString(TypeString)) != 0
		})
	})
	return written
}

// WriteContent is one pasteboard write. HTML and RTF keep the plain text
// fallback in the same item so applications that do not read rich text
// still paste something.
type WriteContent struct {
	Text     string
	HTML     string
	RTF      string
	ImagePNG []byte
	Files    []string
}

// WritePasteboard replaces the pasteboard with content.
func WritePasteboard(content WriteContent) error {
	var result error
	apple.WithAutoreleasePool(func() {
		result = writePasteboard(generalPasteboard(), content)
	})
	return result
}

func writePasteboard(p objc.ID, content WriteContent) error {
	p.Send(sel("clearContents"))

	if len(content.Files) > 0 {
		urls := objc.ID(class("NSMutableArray")).Send(sel("array"))
		for _, path := range content.Files {
			u := objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString(path))
			urls.Send(sel("addObject:"), u)
		}
		if p.Send(sel("writeObjects:"), urls) == 0 {
			return i18n.Error(i18n.ErrorPasteboardFilesWrite)
		}
		return nil
	}

	if len(content.ImagePNG) > 0 {
		p.Send(sel("setData:forType:"), nsData(content.ImagePNG), nsString(TypePNG))
		return nil
	}

	if content.Text == "" && content.HTML == "" && content.RTF == "" {
		return nil
	}
	if content.HTML == "" && content.RTF == "" {
		p.Send(sel("setString:forType:"), nsString(content.Text), nsString(TypeString))
		return nil
	}

	item := objc.ID(class("NSPasteboardItem")).Send(sel("new"))
	defer item.Send(sel("release"))
	if content.Text != "" {
		item.Send(sel("setString:forType:"), nsString(content.Text), nsString(TypeString))
	}
	if content.HTML != "" {
		item.Send(sel("setString:forType:"), nsString(content.HTML), nsString(TypeHTML))
	}
	if content.RTF != "" {
		item.Send(sel("setString:forType:"), nsString(content.RTF), nsString(TypeRTF))
	}
	items := objc.ID(class("NSMutableArray")).Send(sel("array"))
	items.Send(sel("addObject:"), item)
	if p.Send(sel("writeObjects:"), items) == 0 {
		return i18n.Error(i18n.ErrorPasteboardTextWrite)
	}
	return nil
}

func boardString(p objc.ID, kind string) string {
	value := p.Send(sel("stringForType:"), nsString(kind))
	if value == 0 {
		return ""
	}
	return goString(value)
}

func boardData(p objc.ID, kind string) []byte {
	data := p.Send(sel("dataForType:"), nsString(kind))
	return dataBytes(data)
}

func dataBytes(data objc.ID) []byte {
	if data == 0 {
		return nil
	}
	length := send[uint](data, sel("length"))
	if length == 0 {
		return nil
	}
	src := send[*byte](data, sel("bytes"))
	if src == nil {
		return nil
	}
	out := make([]byte, length)
	copy(out, unsafeSlice(src, length))
	return out
}

func boardFiles(p objc.ID) []string {
	items := p.Send(sel("pasteboardItems"))
	if items == 0 {
		return nil
	}
	count := send[uint](items, sel("count"))
	var paths []string
	for i := uint(0); i < count; i++ {
		item := items.Send(sel("objectAtIndex:"), i)
		if item == 0 {
			continue
		}
		value := item.Send(sel("stringForType:"), nsString(TypeFileURL))
		if value == 0 {
			continue
		}
		path := fileURLPath(goString(value))
		if path == "" {
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

// boardURLText extracts link text when an application writes URL pasteboard
// representations without a plain-text fallback.
func boardURLText(p objc.ID) string {
	urls, sawURLType := boardItemURLs(p)
	if len(urls) > 0 {
		return strings.Join(urls, "\n")
	}
	if urls = boardWebURLs(p); len(urls) > 0 {
		return strings.Join(urls, "\n")
	}
	if sawURLType {
		// AppKit mirrors public.url into the Apple URL pasteboard type; skip
		// it when public.url was already present but empty or whitespace.
		return ""
	}
	return boardAppleURL(p)
}

func boardItemURLs(p objc.ID) ([]string, bool) {
	items := p.Send(sel("pasteboardItems"))
	if items == 0 {
		return nil, false
	}
	urlType := nsString(TypeURL)
	count := send[uint](items, sel("count"))
	var urls []string
	sawURLType := false
	for i := uint(0); i < count; i++ {
		item := items.Send(sel("objectAtIndex:"), i)
		if item == 0 {
			continue
		}
		types := item.Send(sel("types"))
		if types == 0 || !send[bool](types, sel("containsObject:"), urlType) {
			continue
		}
		sawURLType = true
		value := item.Send(sel("stringForType:"), urlType)
		if value == 0 {
			continue
		}
		if trimmed := strings.TrimSpace(goString(value)); trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	return urls, sawURLType
}

func boardWebURLs(p objc.ID) []string {
	plist := p.Send(sel("propertyListForType:"), nsString(typeWebURLsWithTitles))
	if plist == 0 || !send[bool](plist, sel("isKindOfClass:"), objc.ID(class("NSArray"))) {
		return nil
	}
	if send[uint](plist, sel("count")) == 0 {
		return nil
	}
	first := plist.Send(sel("objectAtIndex:"), uint(0))
	if first == 0 || !send[bool](first, sel("isKindOfClass:"), objc.ID(class("NSArray"))) {
		return nil
	}
	count := send[uint](first, sel("count"))
	var urls []string
	for i := uint(0); i < count; i++ {
		entry := first.Send(sel("objectAtIndex:"), i)
		if entry == 0 || !send[bool](entry, sel("isKindOfClass:"), objc.ID(classNSString)) {
			continue
		}
		if trimmed := strings.TrimSpace(goString(entry)); trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	return urls
}

func boardAppleURL(p objc.ID) string {
	types := p.Send(sel("types"))
	if types == 0 || !send[bool](types, sel("containsObject:"), nsString(typeAppleURL)) {
		return ""
	}
	value := objc.ID(class("NSURL")).Send(sel("URLFromPasteboard:"), p)
	if value == 0 || send[bool](value, sel("isFileURL")) {
		return ""
	}
	if goString(value.Send(sel("scheme"))) == "" {
		return ""
	}
	return strings.TrimSpace(goString(value.Send(sel("absoluteString"))))
}

// fileURLPath resolves a pasteboard file URL to the file's real path.
// Finder can hand out /.file/id= file-reference URLs, which NSURL
// translates to the referenced path; parsing the URL text alone would
// keep the opaque reference and the file would look missing.
func fileURLPath(raw string) string {
	if raw == "" {
		return ""
	}
	if value := objc.ID(class("NSURL")).Send(sel("URLWithString:"), nsString(raw)); value != 0 {
		if resolved := value.Send(sel("filePathURL")); resolved != 0 {
			value = resolved
		}
		if send[bool](value, sel("isFileURL")) {
			if path := goString(value.Send(sel("path"))); path != "" {
				return path
			}
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "file" || parsed.Path == "" {
		return ""
	}
	return parsed.Path
}

func tiffToPNG(tiff []byte) []byte {
	if len(tiff) == 0 {
		return nil
	}
	image := objc.ID(class("NSImage")).Send(sel("alloc"))
	image = image.Send(sel("initWithData:"), nsData(tiff))
	if image == 0 {
		return nil
	}
	defer image.Send(sel("release"))
	rep := objc.ID(class("NSBitmapImageRep")).Send(sel("imageRepWithData:"), image.Send(sel("TIFFRepresentation")))
	if rep == 0 {
		return nil
	}
	properties := objc.ID(class("NSDictionary")).Send(sel("dictionary"))
	return dataBytes(rep.Send(sel("representationUsingType:properties:"), 4, properties))
}

func nsData(b []byte) objc.ID {
	if len(b) == 0 {
		return objc.ID(class("NSData")).Send(sel("data"))
	}
	return objc.ID(class("NSData")).Send(sel("dataWithBytes:length:"), &b[0], uint(len(b)))
}
