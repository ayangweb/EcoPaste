package storage

import (
	"image"
	"os"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// ImagePixelSize reports an image file's natural size, which a
// file-copied image uses to size its list preview. Files the process
// cannot read (for example protected folders without Full Disk Access)
// and formats the standard decoders cannot read report false, so the row
// falls back to a regular file entry instead of an empty image block.
func ImagePixelSize(path string) (int, int, bool) {
	if path == "" {
		return 0, 0, false
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return 0, 0, false
	}
	return config.Width, config.Height, true
}
