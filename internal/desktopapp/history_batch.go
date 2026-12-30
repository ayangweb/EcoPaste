package desktopapp

import (
	"context"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
)

func runHistoryBatch(ctx context.Context, r presentation.BatchRequest, service *clipboard.Service, store *settings.Store, trigger func(sound.Event), hide func(), paste func(context.Context) error) (bool, error) {
	if r.Action == presentation.BatchPaste && paste == nil {
		return false, i18n.Error(i18n.ShellUnavailable)
	}
	changed, err := service.ApplyBatch(ctx, r)
	if err != nil {
		return changed, err
	}
	switch r.Action {
	case presentation.BatchCopy:
		trigger(sound.Copy)
		if store.Snapshot().Clipboard.Content.CopyThenHideWindow && hide != nil {
			hide()
		}
	case presentation.BatchPaste:
		return changed, paste(ctx)
	}
	return changed, nil
}
