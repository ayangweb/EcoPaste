package app

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/storage"
)

// changeDataDir migrates the live data into parent/EcoPasteData/<mode>,
// repoints the bootstrap manifest and switches every live data consumer to
// the new root without restarting the process.
func (r *clipboardRuntime) changeDataDir(ctx context.Context, parent string) (*storage.Paths, error) {
	r.dataMu.Lock()
	defer r.dataMu.Unlock()
	paths, err := storage.ChangeRoot(ctx, storage.Mode(), r.paths, parent, r.db.Snapshot, r.reloadDataStateLocked)
	if err != nil {
		return nil, err
	}
	return paths, nil
}

// restoreDefaultDataDir migrates the live data back to the default data
// directory in-process and removes the previous custom directory. The old
// default directory stays beside it as a timestamped backup.
func (r *clipboardRuntime) restoreDefaultDataDir(ctx context.Context) (*storage.Paths, error) {
	r.dataMu.Lock()
	defer r.dataMu.Unlock()
	return storage.RestoreDefaultRoot(ctx, storage.Mode(), r.paths, r.db.Snapshot, r.reloadDataStateLocked)
}
