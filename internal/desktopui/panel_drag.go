package desktopui

import (
	"context"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

// dragFiles resolves the file paths a history row hands to the system when
// dragged out. The NSGo desktop drag API carries files only, so the model
// supplies real files for file entries, the stored PNG for images and a
// staged text file for text entries.
func (s *panelState) dragFiles(item presentation.HistoryRow) []string {
	if s.model.ReadOnly || s.model.History == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ids := []string{item.ID}
	if s.multi.Position(item.ID) > 0 {
		ids = s.multi.Request(presentation.BatchCopy, "").IDs
	}
	var paths []string
	for _, id := range ids {
		files, err := s.model.History.DragFiles(ctx, id)
		if err != nil {
			slog.Error("resolve history drag files", "module", "desktopui.panel", "error", err)
			s.failNotice(i18n.NoticeDragFailed, err)
			return nil
		}
		if len(files) == 0 {
			return nil
		}
		paths = append(paths, files...)
	}
	return paths
}

// finishRowDrag mirrors the macOS table: a drop another app accepted dismisses
// an unpinned panel, while a cancelled drag leaves it open.
func (s *panelState) finishRowDrag(op core.DragOperation) {
	if op == core.DragCancelled || s.pinned.Get() {
		return
	}
	if s.model.OnHide != nil {
		s.model.OnHide()
	}
}

// historyListScrollbarInset is the width of NSGo's overlay scrollbar strip on
// the list's trailing edge; presses there keep scrolling instead of dragging.
const historyListScrollbarInset = 10

// blankListDragAt reports whether a point in the main window's points lands on
// the history list background rather than on a row card or its scrollbar.
// macOS starts a panel drag from the table's empty area and row spacing too,
// while NSGo's scroll view owns presses across the whole list. The native
// window layer consumes the press before NSGo sees it, so anything drawn over
// the list (dialogs, menus, popovers) must keep the press: the reference hit
// test skips points whose topmost view is outside the list area, including
// views below a modal.
func (s *panelState) blankListDragAt(x, y float64) bool {
	if s == nil || s.listAreaRef == nil {
		return false
	}
	area, ok := s.listAreaRef.Bounds()
	if !ok || area.Size.Width <= 0 || area.Size.Height <= 0 {
		return false
	}
	areaLeft, areaTop := float64(area.Origin.X), float64(area.Origin.Y)
	areaRight, areaBottom := areaLeft+float64(area.Size.Width), areaTop+float64(area.Size.Height)
	if x < areaLeft || x >= areaRight || y < areaTop || y >= areaBottom {
		return false
	}
	if x >= areaRight-historyListScrollbarInset {
		return false
	}
	for _, entry := range s.rowRefs {
		if entry.ref == nil {
			continue
		}
		card, ok := entry.ref.Bounds()
		if !ok {
			continue
		}
		left := float64(card.Origin.X) - historyRowLeadingInset
		right := float64(card.Origin.X) + float64(card.Size.Width) + historyRowTrailingInset
		top := float64(card.Origin.Y)
		bottom := top + float64(card.Size.Height)
		if x >= left && x < right && y >= top && y < bottom {
			return false
		}
	}
	_, hit := s.listAreaRef.HitTest(core.Point{X: core.Points(x), Y: core.Points(y)})
	return hit
}
