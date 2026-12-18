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
	paths, err := s.model.History.DragFiles(ctx, item.ID)
	if err != nil {
		slog.Error("resolve history drag files", "module", "desktopui.panel", "error", err)
		s.failNotice(i18n.NoticeDragFailed, err)
		return nil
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
