//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// ConfirmDeleteGroup asks before deleting a group. Clipboard items in
// the group remain in history.
func ConfirmDeleteGroup(name string) bool {
	confirmed := false
	onMain(func() {
		alert := newAlert(i18n.Tf(i18n.GroupDeleteTitle, name), i18n.T(i18n.GroupDeleteBody),
			i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		confirmed = runPanelAlert(alert) == 1000
	})
	return confirmed
}

// centerDialogOverRect centers dialog on anchor and keeps it inside the
// anchor's screen.
func centerDialogOverRect(dialog objc.ID, anchor presentation.Rect) {
	frame := send[CGRect](dialog, sel("frame"))
	frame.Origin = cgPoint(presentation.DialogOrigin(panelSize(frame.Size), anchor, screensBounds()))
	dialog.Send(sel("setFrameOrigin:"), frame.Origin)
}

// centerDialogOverWindow centers dialog on the frame of anchor.
func centerDialogOverWindow(dialog, anchor objc.ID) {
	centerDialogOverRect(dialog, panelRect(send[CGRect](anchor, sel("frame"))))
}

func placeDialogOverPanel(window objc.ID) {
	panel, ok := PanelFrameOf()
	if !ok {
		return
	}
	centerDialogOverRect(window, panel)
}
