package app

import (
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// iconStore persists one PNG icon and reports the file name it used.
type iconStore interface {
	StorePNG(data []byte) (string, error)
}

// storeIconPNG downscales an icon to maxEdge and persists it, returning nil
// when there is nothing to store. Native icon rendering already produces the
// canonical 8-bit RGBA image at that edge, so it skips the decode and
// re-encode DownscalePNG would otherwise spend on every new icon.
func storeIconPNG(store iconStore, data []byte, maxEdge int) *string {
	if len(data) == 0 {
		return nil
	}
	if !storage.IsCanonicalIconPNG(data, maxEdge) {
		if resized, err := storage.DownscalePNG(data, maxEdge); err == nil {
			data = resized
		}
	}
	name, err := store.StorePNG(data)
	if err != nil {
		return nil
	}
	return &name
}
