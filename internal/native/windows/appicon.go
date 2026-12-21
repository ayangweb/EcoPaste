//go:build windows

package windows

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"syscall"
	"unsafe"
)

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")

	privateExtractIcons = user32.NewProc("PrivateExtractIconsW")
	destroyIcon         = user32.NewProc("DestroyIcon")
	drawIconEx          = user32.NewProc("DrawIconEx")

	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	deleteDC           = gdi32.NewProc("DeleteDC")
	createDIBSection   = gdi32.NewProc("CreateDIBSection")
	selectObjectProc   = gdi32.NewProc("SelectObject")
	deleteObject       = gdi32.NewProc("DeleteObject")
)

const (
	appIconPixels = 64
	diNormal      = 0x0003
	dibRGBColors  = 0
)

// iconBitmapInfo matches BITMAPINFOHEADER. A 32-bit BI_RGB DIB needs no
// palette, so the header alone is a complete BITMAPINFO.
type iconBitmapInfo struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// AppIconPNG extracts the first icon from the executable or resource library
// at path and returns it as a 64x64 PNG with straight alpha. It returns nil
// when the file has no extractable icon.
func AppIconPNG(path string) []byte {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var hIcon uintptr
	var iconID uint32
	extracted, _, _ := privateExtractIcons.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		appIconPixels,
		appIconPixels,
		uintptr(unsafe.Pointer(&hIcon)),
		uintptr(unsafe.Pointer(&iconID)),
		1,
		0,
	)
	if extracted == 0 || hIcon == 0 {
		return nil
	}
	defer destroyIcon.Call(hIcon)
	return iconHandlePNG(hIcon, appIconPixels)
}

// iconHandlePNG renders an HICON into a straight-alpha RGBA PNG at the
// requested square edge. The caller owns hIcon and destroys it.
func iconHandlePNG(hIcon uintptr, pixels int) []byte {
	if hIcon == 0 || pixels <= 0 {
		return nil
	}
	hdc, _, _ := createCompatibleDC.Call(0)
	if hdc == 0 {
		return nil
	}
	defer deleteDC.Call(hdc)

	header := iconBitmapInfo{
		Size:        uint32(unsafe.Sizeof(iconBitmapInfo{})),
		Width:       int32(pixels),
		Height:      -int32(pixels), // negative height selects a top-down DIB
		Planes:      1,
		BitCount:    32,
		Compression: 0, // BI_RGB
	}
	var bits unsafe.Pointer
	hBitmap, _, _ := createDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&header)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hBitmap == 0 {
		return nil
	}
	defer deleteObject.Call(hBitmap)
	if bits == nil {
		return nil
	}

	previous, _, _ := selectObjectProc.Call(hdc, hBitmap)
	if previous == 0 {
		return nil
	}
	defer selectObjectProc.Call(hdc, previous)

	result, _, _ := drawIconEx.Call(hdc, 0, 0, hIcon, uintptr(pixels), uintptr(pixels), 0, 0, diNormal)
	if result == 0 {
		return nil
	}

	raw := unsafe.Slice((*byte)(bits), pixels*pixels*4)
	icon := image.NewNRGBA(image.Rect(0, 0, pixels, pixels))
	hasAlpha := false
	for i := 0; i < pixels*pixels; i++ {
		if raw[i*4+3] != 0 {
			hasAlpha = true
			break
		}
	}
	for i := 0; i < pixels*pixels; i++ {
		b, g, r, a := raw[i*4], raw[i*4+1], raw[i*4+2], raw[i*4+3]
		if !hasAlpha {
			// Legacy icons without an alpha channel paint onto black; treat
			// any painted pixel as opaque.
			if b|g|r == 0 {
				a = 0
			} else {
				a = 0xff
			}
		} else if a > 0 && a < 0xff {
			// DrawIconEx blends into a zeroed DIB, leaving premultiplied
			// color; PNG expects straight alpha.
			r = uint8(min(0xff, (int(r)*0xff+int(a)/2)/int(a)))
			g = uint8(min(0xff, (int(g)*0xff+int(a)/2)/int(a)))
			b = uint8(min(0xff, (int(b)*0xff+int(a)/2)/int(a)))
		}
		offset := i * 4
		icon.Pix[offset] = r
		icon.Pix[offset+1] = g
		icon.Pix[offset+2] = b
		icon.Pix[offset+3] = a
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, icon); err != nil {
		return nil
	}
	return encoded.Bytes()
}
