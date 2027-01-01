package presentation

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryNoteVisibilityModes(t *testing.T) {
	for _, mode := range []settings.NoteDisplay{settings.NoteDisplayBoth, settings.NoteDisplayHover, settings.NoteDisplayOnly} {
		for _, reveal := range []bool{false, true} {
			for _, note := range []string{"", " \n\t　", "a note"} {
				want := note == "a note" && (mode == settings.NoteDisplayOnly || (mode == settings.NoteDisplayHover && !reveal))
				if got := HistoryNoteReplacesContent(note, mode, reveal); got != want {
					t.Errorf("note=%q mode=%s reveal=%v: replaces=%v want=%v", note, mode, reveal, got, want)
				}
			}
		}
	}
}

func TestHistoryNotePreviewCompactsOnlyTheDisplayText(t *testing.T) {
	for _, tc := range []struct {
		note string
		want string
	}{
		{"", ""},
		{" \n\t　", ""},
		{"  project note  ", "project note"},
		{"first\r\nsecond\tthird", "first second third"},
		{"同一备注\n不同内容 📝", "同一备注 不同内容 📝"},
	} {
		want := tc.want
		if want != "" {
			want = i18n.T(i18n.NoteDetailPrefix) + want
		}
		if got := HistoryNotePreview(tc.note); got != want {
			t.Errorf("note preview = %q, want %q", got, want)
		}
	}
}
