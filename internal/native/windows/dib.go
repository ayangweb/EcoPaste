//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math/bits"
)

const (
	biRGB         = 0
	biBitfields   = 3
	biAlphaBits   = 6
	dibHeaderSize = 40
)

// dibToPNG decodes a clipboard DIB (BITMAPINFOHEADER/V4/V5) into PNG.
func dibToPNG(data []byte) ([]byte, error) {
	if len(data) < dibHeaderSize {
		return nil, errors.New("dib: header too small")
	}
	headerSize := int(binary.LittleEndian.Uint32(data[0:4]))
	if headerSize < dibHeaderSize || headerSize > len(data) {
		return nil, errors.New("dib: invalid header size")
	}
	width := int(int32(binary.LittleEndian.Uint32(data[4:8])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(data[8:12])))
	bitCount := int(binary.LittleEndian.Uint16(data[14:16]))
	compression := binary.LittleEndian.Uint32(data[16:20])
	topDown := rawHeight < 0
	height := rawHeight
	if topDown {
		height = -height
	}
	if width <= 0 || height <= 0 {
		return nil, errors.New("dib: invalid dimensions")
	}
	if !((compression == biRGB && (bitCount == 24 || bitCount == 32)) ||
		((compression == biBitfields || compression == biAlphaBits) && bitCount == 32)) {
		return nil, errors.New("dib: unsupported pixel format")
	}

	masksStart := headerSize
	if headerSize >= 52 {
		masksStart = 40
	}
	mask := func(offset int) uint32 {
		if masksStart+offset+4 > len(data) {
			return 0
		}
		return binary.LittleEndian.Uint32(data[masksStart+offset : masksStart+offset+4])
	}
	var redMask, greenMask, blueMask, alphaMask uint32
	if compression == biBitfields || compression == biAlphaBits {
		redMask, greenMask, blueMask = mask(0), mask(4), mask(8)
		if headerSize >= 56 || headerSize >= 108 {
			alphaMask = mask(12)
		}
	}

	pixelOffset := headerSize
	if compression == biBitfields && headerSize == dibHeaderSize {
		pixelOffset += 12
	}
	if bitCount <= 8 {
		paletteEntries := int(binary.LittleEndian.Uint32(data[32:36]))
		if paletteEntries == 0 {
			paletteEntries = 1 << bitCount
		}
		pixelOffset += paletteEntries * 4
	}
	stride := ((width*bitCount + 31) / 32) * 4
	if pixelOffset+stride*height > len(data) {
		return nil, errors.New("dib: pixel data truncated")
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	allAlphaZero := bitCount == 32
	for y := 0; y < height; y++ {
		srcY := y
		if !topDown {
			srcY = height - 1 - y
		}
		row := data[pixelOffset+srcY*stride : pixelOffset+srcY*stride+stride]
		for x := 0; x < width; x++ {
			var r, g, b, a uint8
			switch {
			case bitCount == 24:
				off := x * 3
				b, g, r, a = row[off], row[off+1], row[off+2], 255
			case compression == biRGB:
				off := x * 4
				b, g, r, a = row[off], row[off+1], row[off+2], row[off+3]
				if a != 0 {
					allAlphaZero = false
				}
			default:
				value := binary.LittleEndian.Uint32(row[x*4 : x*4+4])
				r = extractChannel(value, redMask)
				g = extractChannel(value, greenMask)
				b = extractChannel(value, blueMask)
				if alphaMask != 0 {
					a = extractChannel(value, alphaMask)
				} else {
					a = 255
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	if allAlphaZero {
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func extractChannel(value, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := bits.TrailingZeros32(mask)
	maxValue := mask >> shift
	if maxValue == 0 {
		return 0
	}
	v := (value >> shift) & maxValue
	return uint8((v*255 + maxValue/2) / maxValue)
}

// pngToDIB encodes PNG as a 32-bit BI_RGB clipboard DIB.
func pngToDIB(data []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, errors.New("dib: invalid image size")
	}
	stride := width * 4
	header := make([]byte, dibHeaderSize)
	binary.LittleEndian.PutUint32(header[0:4], dibHeaderSize)
	binary.LittleEndian.PutUint32(header[4:8], uint32(int32(width)))
	binary.LittleEndian.PutUint32(header[8:12], uint32(int32(height)))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], 32)
	binary.LittleEndian.PutUint32(header[16:20], biRGB)
	binary.LittleEndian.PutUint32(header[20:24], uint32(stride*height))
	pixels := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		dstRow := pixels[(height-1-y)*stride : (height-1-y)*stride+stride]
		for x := 0; x < width; x++ {
			r, g, b, a := src.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			off := x * 4
			dstRow[off] = uint8(b >> 8)
			dstRow[off+1] = uint8(g >> 8)
			dstRow[off+2] = uint8(r >> 8)
			dstRow[off+3] = uint8(a >> 8)
		}
	}
	return append(header, pixels...), nil
}
