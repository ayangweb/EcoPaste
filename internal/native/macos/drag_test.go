//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// dragTestPasteboard returns one named pasteboard per test, so concurrent or
// repeated runs never read each other's items.
func dragTestPasteboard(t *testing.T, name string) objc.ID {
	t.Helper()
	pasteboard := objc.ID(class("NSPasteboard")).Send(sel("pasteboardWithName:"), nsString(name))
	if pasteboard == 0 {
		t.Fatal("named pasteboard was not created")
	}
	t.Cleanup(func() { pasteboard.Send(sel("releaseGlobally")) })
	pasteboard.Send(sel("clearContents"))
	return pasteboard
}

// writeDragRow is the whole path a drag takes: the panel turns one row into
// pasteboard items through its payload provider.
func writeDragRow(t *testing.T, pasteboard objc.ID, payload presentation.DragPayload) bool {
	t.Helper()
	panel := NewPanel(nil).(*Panel)
	t.Cleanup(func() { panel.Close() })
	panel.rows = []presentation.HistoryRow{{ID: "row-1"}}
	panel.drag = func(id string) (presentation.DragPayload, bool) {
		return payload, id == "row-1"
	}
	indexes := objc.ID(class("NSIndexSet")).Send(sel("indexSetWithIndex:"), int64(0))
	return panel.writeDragItems(pasteboard, indexes)
}

func pasteboardItems(t *testing.T, pasteboard objc.ID) []objc.ID {
	t.Helper()
	items := pasteboard.Send(sel("pasteboardItems"))
	if items == 0 {
		return nil
	}
	count := int(send[uint64](items, sel("count")))
	out := make([]objc.ID, 0, count)
	for i := range count {
		out = append(out, items.Send(sel("objectAtIndex:"), int64(i)))
	}
	return out
}

func itemString(item objc.ID, kind string) string {
	value := item.Send(sel("stringForType:"), nsString(kind))
	if value == 0 {
		return ""
	}
	return goString(value)
}

func itemHasType(item objc.ID, kind string) bool {
	return item.Send(sel("dataForType:"), nsString(kind)) != 0
}

func TestDragTextCarriesPlainRichAndLink(t *testing.T) {
	pasteboard := dragTestPasteboard(t, "EcoPasteDragText")
	payload := presentation.DragPayload{
		Text: "https://example.com/docs",
		HTML: "<a href=\"https://example.com/docs\">https://example.com/docs</a>",
		RTF:  "{\\rtf1 https://example.com/docs}",
		URL:  "https://example.com/docs",
	}
	if !writeDragRow(t, pasteboard, payload) {
		t.Fatal("text payload produced no drag")
	}
	items := pasteboardItems(t, pasteboard)
	if len(items) != 1 {
		t.Fatalf("drag items = %d, want 1", len(items))
	}
	if got := itemString(items[0], TypeString); got != payload.Text {
		t.Errorf("plain text = %q, want %q", got, payload.Text)
	}
	if got := itemString(items[0], TypeHTML); got != payload.HTML {
		t.Errorf("html = %q, want %q", got, payload.HTML)
	}
	if got := itemString(items[0], TypeRTF); got != payload.RTF {
		t.Errorf("rtf = %q, want %q", got, payload.RTF)
	}
	if got := itemString(items[0], TypeURL); got != payload.URL {
		t.Errorf("url = %q, want %q", got, payload.URL)
	}
}

func TestDragImageCarriesDataAndFileURL(t *testing.T) {
	pasteboard := dragTestPasteboard(t, "EcoPasteDragImage")
	png := testPNGImage(t)
	staged := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(staged, png, 0o644); err != nil {
		t.Fatal(err)
	}
	if !writeDragRow(t, pasteboard, presentation.DragPayload{ImageData: png, ImageFile: staged}) {
		t.Fatal("image payload produced no drag")
	}
	items := pasteboardItems(t, pasteboard)
	if len(items) != 1 {
		t.Fatalf("drag items = %d, want 1", len(items))
	}
	item := items[0]
	if got := item.Send(sel("dataForType:"), nsString(TypePNG)); got == 0 {
		t.Fatal("drag carries no PNG data")
	} else if data := dataBytes(got); string(data) != string(png) {
		t.Errorf("PNG data differs: got %d bytes, want %d", len(data), len(png))
	}
	// AppKit derives TIFF from the PNG data when the item is written, so a
	// target that only reads TIFF still receives the picture.
	if tiff := pasteboard.Send(sel("dataForType:"), nsString(TypeTIFF)); tiff == 0 {
		t.Error("drag offers no TIFF data, so TIFF-only targets receive nothing")
	} else if len(dataBytes(tiff)) == 0 {
		t.Error("drag TIFF data is empty")
	}
	if got := itemString(item, TypeFileURL); got != "file://"+staged {
		t.Errorf("file url = %q, want file://%s", got, staged)
	}
	// Finder and chat apps read the legacy filename list rather than the URL
	// string, so the same staged path has to appear there too.
	if names := filenameList(t, pasteboard); len(names) != 1 || names[0] != staged {
		t.Errorf("filename list = %v, want [%s]", names, staged)
	}
}

// filenameList reads NSFilenamesPboardType, the flavour file drop targets use
// to resolve dropped paths.
func filenameList(t *testing.T, pasteboard objc.ID) []string {
	t.Helper()
	list := pasteboard.Send(sel("propertyListForType:"), nsString("NSFilenamesPboardType"))
	if list == 0 {
		return nil
	}
	count := int(send[uint64](list, sel("count")))
	names := make([]string, 0, count)
	for i := range count {
		names = append(names, goString(list.Send(sel("objectAtIndex:"), int64(i))))
	}
	return names
}

// TestDragRoundTripThroughReader proves a dragged entry reads back as the same
// content, so a drop target that copies the drag into a new pasteboard — or a
// second EcoPaste instance — still recognises type and payload.
func TestDragRoundTripThroughReader(t *testing.T) {
	imageBoard := dragTestPasteboard(t, "EcoPasteDragRoundTripImage")
	png := testPNGImage(t)
	if !writeDragRow(t, imageBoard, presentation.DragPayload{ImageData: png}) {
		t.Fatal("image payload produced no drag")
	}
	if reading := readBoard(imageBoard); string(reading.PNG) != string(png) {
		t.Errorf("image round trip = %d bytes, want %d", len(reading.PNG), len(png))
	}

	textBoard := dragTestPasteboard(t, "EcoPasteDragRoundTripText")
	payload := presentation.DragPayload{Text: "hello", HTML: "<b>hello</b>", RTF: "{\\rtf1 hello}"}
	if !writeDragRow(t, textBoard, payload) {
		t.Fatal("text payload produced no drag")
	}
	reading := readBoard(textBoard)
	if reading.Text != payload.Text || reading.HTML != payload.HTML || reading.RTF != payload.RTF {
		t.Errorf("text round trip = %q / %q / %q", reading.Text, reading.HTML, reading.RTF)
	}
}

func TestDragImageWithoutStagedFileKeepsData(t *testing.T) {
	pasteboard := dragTestPasteboard(t, "EcoPasteDragImageBytes")
	if !writeDragRow(t, pasteboard, presentation.DragPayload{ImageData: testPNGImage(t)}) {
		t.Fatal("image bytes alone produced no drag")
	}
	items := pasteboardItems(t, pasteboard)
	if len(items) != 1 {
		t.Fatalf("drag items = %d, want 1", len(items))
	}
	if !itemHasType(items[0], TypePNG) {
		t.Error("drag lost its PNG data")
	}
	if got := itemString(items[0], TypeFileURL); got != "" {
		t.Errorf("file url = %q, want none", got)
	}
}

func TestDragCombinedFormatsKeepsEveryRepresentation(t *testing.T) {
	pasteboard := dragTestPasteboard(t, "EcoPasteDragCombined")
	png := testPNGImage(t)
	files := []string{"/tmp/a.txt", "/tmp/b.txt"}
	payload := presentation.DragPayload{
		Text: "combined", HTML: "<b>combined</b>", RTF: `{\rtf1 combined}`,
		ImageData: png, Files: files,
	}
	if !writeDragRow(t, pasteboard, payload) {
		t.Fatal("combined payload produced no drag")
	}
	items := pasteboardItems(t, pasteboard)
	if len(items) != len(files) {
		t.Fatalf("drag items = %d, want %d", len(items), len(files))
	}
	if got := itemString(items[0], TypeString); got != payload.Text {
		t.Errorf("plain text = %q, want %q", got, payload.Text)
	}
	if got := itemString(items[0], TypeHTML); got != payload.HTML {
		t.Errorf("html = %q, want %q", got, payload.HTML)
	}
	if got := itemString(items[0], TypeRTF); got != payload.RTF {
		t.Errorf("rtf = %q, want %q", got, payload.RTF)
	}
	if items[0].Send(sel("dataForType:"), nsString(TypePNG)) == 0 {
		t.Error("combined drag lost PNG data")
	}
	for i, path := range files {
		if got := itemString(items[i], TypeFileURL); got != "file://"+path {
			t.Errorf("item %d file url = %q, want file://%s", i, got, path)
		}
	}
	reading := readBoard(pasteboard)
	if reading.Text != payload.Text || reading.HTML != payload.HTML || reading.RTF != payload.RTF ||
		string(reading.PNG) != string(png) || len(reading.Files) != len(files) {
		t.Errorf("combined drag round trip = %+v", reading)
	}
}

func TestDragCombinedTextAndImageCarriesBoth(t *testing.T) {
	pasteboard := dragTestPasteboard(t, "EcoPasteDragTextImage")
	png := testPNGImage(t)
	payload := presentation.DragPayload{Text: "caption", HTML: "<b>caption</b>", ImageData: png}
	if !writeDragRow(t, pasteboard, payload) {
		t.Fatal("text and image payload produced no drag")
	}
	items := pasteboardItems(t, pasteboard)
	if len(items) != 1 {
		t.Fatalf("drag items = %d, want 1", len(items))
	}
	if got := itemString(items[0], TypeString); got != payload.Text {
		t.Errorf("plain text = %q, want %q", got, payload.Text)
	}
	if items[0].Send(sel("dataForType:"), nsString(TypePNG)) == 0 {
		t.Error("text and image drag lost PNG data")
	}
}

func TestDragFilesWritesEveryURL(t *testing.T) {
	files := []string{"/tmp/a.txt", "/tmp/b.txt", "/tmp/c.txt"}
	pasteboard := dragTestPasteboard(t, "EcoPasteDragFiles")
	if !writeDragRow(t, pasteboard, presentation.DragPayload{Files: files}) {
		t.Fatal("file payload produced no drag")
	}
	items := pasteboardItems(t, pasteboard)
	if len(items) != len(files) {
		t.Fatalf("drag items = %d, want %d", len(items), len(files))
	}
	for i, path := range files {
		if got, want := itemString(items[i], TypeFileURL), "file://"+path; got != want {
			t.Errorf("item %d = %q, want %q", i, got, want)
		}
	}
}

func TestDragWithoutRepresentationDoesNotStart(t *testing.T) {
	pasteboard := dragTestPasteboard(t, "EcoPasteDragEmpty")
	if writeDragRow(t, pasteboard, presentation.DragPayload{}) {
		t.Fatal("empty payload started a drag")
	}
	if items := pasteboardItems(t, pasteboard); len(items) != 0 {
		t.Errorf("empty payload left %d items on the pasteboard", len(items))
	}
}

func TestShouldHideAfterDrag(t *testing.T) {
	cases := []struct {
		name       string
		visible    bool
		accepted   bool
		key        bool
		active     bool
		pinned     bool
		suppressed bool
		want       bool
	}{
		{name: "accepted external drop", visible: true, accepted: true, key: true, active: true, want: true},
		{name: "inactive app", visible: true, key: true, want: true},
		{name: "cancelled drag", visible: true, key: true, active: true},
		{name: "window lost key", visible: true, active: true, want: true},
		{name: "hidden panel"},
		{name: "pinned panel", visible: true, accepted: true, key: true, active: true, pinned: true},
		{name: "suppressed panel", visible: true, accepted: true, key: true, active: true, suppressed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldHideAfterDrag(tc.visible, tc.accepted, tc.key, tc.active, tc.pinned, tc.suppressed)
			if got != tc.want {
				t.Errorf("shouldHideAfterDrag() = %v, want %v", got, tc.want)
			}
		})
	}
}

// testPNGImage renders a small opaque PNG for pasteboard round trips.
func testPNGImage(t *testing.T) []byte {
	t.Helper()
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"), CGSize{Width: 24, Height: 16})
	if image == 0 {
		t.Fatal("NSImage was not created")
	}
	image.Send(sel("lockFocus"))
	objc.ID(class("NSColor")).Send(sel("systemBlueColor")).Send(sel("set"))
	objc.ID(class("NSBezierPath")).Send(sel("fillRect:"), CGRect{Size: CGSize{Width: 24, Height: 16}})
	image.Send(sel("unlockFocus"))
	rep := objc.ID(class("NSBitmapImageRep")).Send(sel("imageRepWithData:"), image.Send(sel("TIFFRepresentation")))
	image.Send(sel("release"))
	if rep == 0 {
		t.Fatal("bitmap representation was not created")
	}
	properties := objc.ID(class("NSDictionary")).Send(sel("dictionary"))
	data := dataBytes(rep.Send(sel("representationUsingType:properties:"), 4, properties))
	if len(data) == 0 {
		t.Fatal("PNG bytes were not produced")
	}
	return data
}
