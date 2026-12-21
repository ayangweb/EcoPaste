//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"math/bits"
	"sync"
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
	switch {
	case compression == biRGB && (bitCount == 1 || bitCount == 4 || bitCount == 8 || bitCount == 16 || bitCount == 24 || bitCount == 32):
	case compression == biBitfields && (bitCount == 16 || bitCount == 32):
	case compression == biAlphaBits && bitCount == 32:
	default:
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
	masksEnd := masksStart
	if compression == biBitfields || compression == biAlphaBits {
		redMask, greenMask, blueMask = mask(0), mask(4), mask(8)
		maskBytes := 12
		if compression == biAlphaBits {
			// BI_ALPHABITFIELDS with a 40-byte header stores four masks after
			// the header; V4/V5 headers carry the alpha mask in the header.
			alphaMask = mask(12)
			maskBytes = 16
		} else if headerSize >= 56 {
			alphaMask = mask(12)
		}
		masksEnd = masksStart + maskBytes
	}
	if bitCount == 16 && compression == biRGB {
		redMask, greenMask, blueMask = 0x7c00, 0x03e0, 0x001f
	}

	pixelOffset := max(headerSize, masksEnd)
	var palette [][3]byte
	if compression == biRGB && bitCount <= 8 {
		paletteEntries := int(binary.LittleEndian.Uint32(data[32:36]))
		if paletteEntries == 0 || paletteEntries > 1<<bitCount {
			paletteEntries = 1 << bitCount
		}
		if paletteEntries > (len(data)-pixelOffset)/4 {
			return nil, errors.New("dib: palette truncated")
		}
		palette = make([][3]byte, paletteEntries)
		for i := range palette {
			off := pixelOffset + i*4
			palette[i] = [3]byte{data[off+2], data[off+1], data[off]}
		}
		pixelOffset += paletteEntries * 4
	}
	stride := ((width*bitCount + 31) / 32) * 4
	if pixelOffset > len(data) || height > (len(data)-pixelOffset)/stride {
		return nil, errors.New("dib: pixel data truncated")
	}

	red := newChannelExtractor(redMask)
	green := newChannelExtractor(greenMask)
	blue := newChannelExtractor(blueMask)
	alpha := newChannelExtractor(alphaMask)
	hasAlpha := alphaMask != 0

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	// A 32-bit BI_RGB DIB commonly leaves the reserved high byte zero; treat
	// that as opaque. Explicit bitfields/V4+ alpha masks carry real alpha.
	allAlphaZero := bitCount == 32 && compression == biRGB
	for y := 0; y < height; y++ {
		srcY := y
		if !topDown {
			srcY = height - 1 - y
		}
		row := data[pixelOffset+srcY*stride : pixelOffset+srcY*stride+stride]
		dst := img.Pix[y*img.Stride : y*img.Stride+width*4]
		switch {
		case bitCount == 24:
			for x := 0; x < width; x++ {
				src, dstOff := x*3, x*4
				dst[dstOff] = row[src+2]
				dst[dstOff+1] = row[src+1]
				dst[dstOff+2] = row[src]
				dst[dstOff+3] = 255
			}
		case bitCount == 32 && compression == biRGB:
			for x := 0; x < width; x++ {
				off := x * 4
				b, g, r, a := row[off], row[off+1], row[off+2], row[off+3]
				dst[off] = r
				dst[off+1] = g
				dst[off+2] = b
				dst[off+3] = a
				if a != 0 {
					allAlphaZero = false
				}
			}
		case bitCount == 32:
			for x := 0; x < width; x++ {
				off := x * 4
				value := binary.LittleEndian.Uint32(row[off : off+4])
				dst[off] = red.extract(value)
				dst[off+1] = green.extract(value)
				dst[off+2] = blue.extract(value)
				if hasAlpha {
					dst[off+3] = alpha.extract(value)
				} else {
					dst[off+3] = 255
				}
			}
		case bitCount == 16:
			for x := 0; x < width; x++ {
				off := x * 4
				value := uint32(binary.LittleEndian.Uint16(row[x*2 : x*2+2]))
				dst[off] = red.extract(value)
				dst[off+1] = green.extract(value)
				dst[off+2] = blue.extract(value)
				if hasAlpha {
					dst[off+3] = alpha.extract(value)
				} else {
					dst[off+3] = 255
				}
			}
		default:
			indexMask := (1 << bitCount) - 1
			for x := 0; x < width; x++ {
				off := x * 4
				bitIndex := x * bitCount
				shift := uint(8 - bitCount - (bitIndex & 7))
				index := int(row[bitIndex>>3]>>shift) & indexMask
				dst[off], dst[off+1], dst[off+2], dst[off+3] = 0, 0, 0, 255
				if index < len(palette) {
					dst[off] = palette[index][0]
					dst[off+1] = palette[index][1]
					dst[off+2] = palette[index][2]
				}
			}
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

// channelExtractor extracts one masked channel from a 32-bit DIB pixel with
// its shift and range precomputed once per image instead of per pixel.
type channelExtractor struct {
	shift uint
	max   uint32
}

func newChannelExtractor(mask uint32) channelExtractor {
	if mask == 0 {
		return channelExtractor{}
	}
	shift := uint(bits.TrailingZeros32(mask))
	return channelExtractor{shift: shift, max: mask >> shift}
}

func (c channelExtractor) extract(value uint32) uint8 {
	if c.max == 0 {
		return 0
	}
	v := (value >> c.shift) & c.max
	if c.max == 0xff {
		return uint8(v)
	}
	return uint8((v*255 + c.max/2) / c.max)
}

var (
	premultipliedOnce  sync.Once
	premultipliedTable [256 * 256]uint8
)

func initPremultipliedTable() {
	premultipliedOnce.Do(func() {
		for alpha := 0; alpha < 256; alpha++ {
			for channel := 0; channel < 256; channel++ {
				value := uint32(channel)
				value |= value << 8
				value *= uint32(alpha)
				value /= 0xff
				premultipliedTable[alpha<<8|channel] = uint8(value >> 8)
			}
		}
	})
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
	pixelSize := width * 4 * height
	buf := make([]byte, dibHeaderSize+pixelSize)
	header := buf[:dibHeaderSize]
	binary.LittleEndian.PutUint32(header[0:4], dibHeaderSize)
	binary.LittleEndian.PutUint32(header[4:8], uint32(int32(width)))
	binary.LittleEndian.PutUint32(header[8:12], uint32(int32(height)))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], 32)
	binary.LittleEndian.PutUint32(header[16:20], biRGB)
	binary.LittleEndian.PutUint32(header[20:24], uint32(pixelSize))
	pixels := buf[dibHeaderSize:]
	stride := width * 4
	if _, ok := src.(*image.NRGBA); ok {
		initPremultipliedTable()
	}
	var palettedPalette [][4]uint8
	if paletted, ok := src.(*image.Paletted); ok {
		palettedPalette = make([][4]uint8, len(paletted.Palette))
		for i, entry := range paletted.Palette {
			r, g, b, a := entry.RGBA()
			palettedPalette[i] = [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
		}
	}
	for y := 0; y < height; y++ {
		dst := pixels[(height-1-y)*stride : (height-1-y)*stride+stride]
		switch img := src.(type) {
		case *image.NRGBA:
			offset := img.PixOffset(bounds.Min.X, bounds.Min.Y+y)
			for x := 0; x < width; x++ {
				px := img.Pix[offset+x*4 : offset+x*4+4]
				alphaRow := int(px[3]) << 8
				dstOff := x * 4
				dst[dstOff] = premultipliedTable[alphaRow|int(px[2])]
				dst[dstOff+1] = premultipliedTable[alphaRow|int(px[1])]
				dst[dstOff+2] = premultipliedTable[alphaRow|int(px[0])]
				dst[dstOff+3] = px[3]
			}
		case *image.RGBA:
			offset := img.PixOffset(bounds.Min.X, bounds.Min.Y+y)
			row := img.Pix[offset : offset+width*4]
			for x := 0; x < width; x++ {
				px := row[x*4 : x*4+4]
				dstOff := x * 4
				dst[dstOff] = px[2]
				dst[dstOff+1] = px[1]
				dst[dstOff+2] = px[0]
				dst[dstOff+3] = px[3]
			}
		case *image.Gray:
			offset := img.PixOffset(bounds.Min.X, bounds.Min.Y+y)
			row := img.Pix[offset : offset+width]
			for x := 0; x < width; x++ {
				value := row[x]
				dstOff := x * 4
				dst[dstOff] = value
				dst[dstOff+1] = value
				dst[dstOff+2] = value
				dst[dstOff+3] = 255
			}
		case *image.Paletted:
			offset := img.PixOffset(bounds.Min.X, bounds.Min.Y+y)
			row := img.Pix[offset : offset+width]
			for x := 0; x < width; x++ {
				c := palettedPalette[row[x]]
				dstOff := x * 4
				dst[dstOff] = c[2]
				dst[dstOff+1] = c[1]
				dst[dstOff+2] = c[0]
				dst[dstOff+3] = c[3]
			}
		default:
			for x := 0; x < width; x++ {
				r, g, b, a := src.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
				dstOff := x * 4
				dst[dstOff] = uint8(b >> 8)
				dst[dstOff+1] = uint8(g >> 8)
				dst[dstOff+2] = uint8(r >> 8)
				dst[dstOff+3] = uint8(a >> 8)
			}
		}
	}
	return buf, nil
}
