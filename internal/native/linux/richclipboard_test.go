//go:build linux

package linux

import (
	"os"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"
)

func TestNormalizeRichText(t *testing.T) {
	if got := normalizeRichText([]byte("\ufeff<b>hi</b>\x00\x00")); got != "<b>hi</b>" {
		t.Fatalf("normalizeRichText = %q, want %q", got, "<b>hi</b>")
	}
	if got := normalizeRichText([]byte("{\\rtf1 a}")); got != "{\\rtf1 a}" {
		t.Fatalf("normalizeRichText RTF = %q", got)
	}
}

func TestSelectRichTargetPrefersCandidateOrder(t *testing.T) {
	offered := map[xproto.Atom]bool{11: true, 22: true}
	if got := selectRichTarget(offered, []xproto.Atom{22, 11}); got != 22 {
		t.Fatalf("selectRichTarget = %d, want 22", got)
	}
	if got := selectRichTarget(offered, []xproto.Atom{33, 11}); got != 11 {
		t.Fatalf("selectRichTarget fallback = %d, want 11", got)
	}
	if got := selectRichTarget(offered, []xproto.Atom{33}); got != 0 {
		t.Fatalf("selectRichTarget missing = %d, want 0", got)
	}
}

func TestRichClipboardRoundTrip(t *testing.T) {
	if os.Getenv("ECOPASTE_X11_TESTS") == "" {
		t.Skip("set ECOPASTE_X11_TESTS=1 with DISPLAY to overwrite the X11 clipboard")
	}
	html := "<p><b>EcoPaste</b> rich text</p>"
	writer, err := WriteRichClipboard(html, "", "EcoPaste rich text")
	if err != nil {
		t.Fatalf("WriteRichClipboard: %v", err)
	}
	defer writer.Close()
	rich, err := ReadRichClipboard(time.Second)
	if err != nil {
		t.Fatalf("ReadRichClipboard: %v", err)
	}
	if rich.HTML != html || rich.RTF != "" {
		t.Fatalf("rich = %+v, want HTML %q", rich, html)
	}

	rtf := `{\rtf1\ansi EcoPaste RTF}`
	writer.Close()
	writer, err = WriteRichClipboard("", rtf, "EcoPaste RTF")
	if err != nil {
		t.Fatalf("WriteRichClipboard RTF: %v", err)
	}
	defer writer.Close()
	rich, err = ReadRichClipboard(time.Second)
	if err != nil {
		t.Fatalf("ReadRichClipboard RTF: %v", err)
	}
	if rich.HTML != "" || rich.RTF != rtf {
		t.Fatalf("rich = %+v, want RTF %q", rich, rtf)
	}

	rtfAll := `{\rtf1\ansi EcoPaste both}`
	writer.Close()
	writer, err = WriteRichClipboard(html, rtfAll, "EcoPaste both")
	if err != nil {
		t.Fatalf("WriteRichClipboard both: %v", err)
	}
	defer writer.Close()
	rich, err = ReadRichClipboard(time.Second)
	if err != nil {
		t.Fatalf("ReadRichClipboard both: %v", err)
	}
	if rich.HTML != html || rich.RTF != "" {
		t.Fatalf("ReadRichClipboard both = %+v, want only HTML %q", rich, html)
	}
	all, err := ReadRichClipboardAll(time.Second)
	if err != nil {
		t.Fatalf("ReadRichClipboardAll: %v", err)
	}
	if all.HTML != html || all.RTF != rtfAll {
		t.Fatalf("ReadRichClipboardAll = %+v, want HTML %q and RTF %q", all, html, rtfAll)
	}
}
