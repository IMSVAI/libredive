package app

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"math"
	"unsafe"

	"golang.org/x/image/draw"
)

// A top-down, premultiplied BGRA DIB. The window thread owns the DC.
// Position and constant alpha can change without rasterizing the artwork again.
type layerSurface struct {
	dc, bitmap, old uintptr
	pixels          []uint32
	width, height   int
	text            string
}

func (s *layerSurface) close() {
	if s.dc != 0 {
		g := overlayGDI.NewProc
		if s.old != 0 {
			g("SelectObject").Call(s.dc, s.old)
		}
		if s.bitmap != 0 {
			g("DeleteObject").Call(s.bitmap)
		}
		g("DeleteDC").Call(s.dc)
	}
	*s = layerSurface{}
}

func (o *overlay) prepare(w, h int) bool {
	s := &o.surface
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return false
	}
	if s.dc != 0 && w == s.width && h == s.height && s.text == o.text {
		return true
	}
	s.close()
	g := overlayGDI.NewProc
	s.dc, _, _ = g("CreateCompatibleDC").Call(0)
	if s.dc == 0 {
		return false
	}
	// BITMAPINFOHEADER: negative height selects top-down rows, BI_RGB.
	info := [10]int32{40, int32(w), -int32(h), 32<<16 | 1}
	var bits unsafe.Pointer
	s.bitmap, _, _ = g("CreateDIBSection").Call(s.dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if s.bitmap == 0 || bits == nil {
		s.close()
		return false
	}
	s.old, _, _ = g("SelectObject").Call(s.dc, s.bitmap)
	if s.old == 0 || s.old == ^uintptr(0) {
		s.close()
		return false
	}
	s.width, s.height, s.text = w, h, o.text
	s.pixels = unsafe.Slice((*uint32)(bits), w*h)
	clear(s.pixels)
	if o.text != "" {
		// GDI provides glyph coverage, not alpha. Composite white glyphs over
		// black and compute the rounded silhouette independently of the desktop.
		r := winRect{Left: int32(o.px(14)), Top: int32(o.px(11)), Right: int32(w) - int32(o.px(14)), Bottom: int32(h)}
		if o.bubblePoll != nil {
			o.drawTextSize(s.dc, &winRect{Right: int32(w), Bottom: int32(h)}, 0x25, 22) // centered single line
		} else if o.card != nil {
			o.card.draw(s.dc, r)
		} else {
			o.drawText(s.dc, &r, 0x8000)
		}
		g("GdiFlush").Call()
		radius := min(float64(o.px(16)), float64(min(w, h))/2)
		for i, p := range s.pixels {
			x, y := i%w, i/w
			dx := max(0., radius-float64(min(x, w-1-x))-0.5)
			dy := max(0., radius-float64(min(y, h-1-y))-0.5)
			alpha := uint32(255)
			if dx > 0 && dy > 0 {
				alpha = uint32(255*max(0., min(1., radius+0.5-math.Hypot(dx, dy))) + 0.5)
			}
			gray := ((p & 255) + (p >> 8 & 255) + (p >> 16 & 255)) / 3
			s.pixels[i] = alpha<<24 | (gray*alpha/255)*0x010101
		}
		return true
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if o.iconOnly {
		src, err := png.Decode(bytes.NewReader(diverPNG))
		if err != nil {
			s.close()
			return false
		}
		draw.ApproxBiLinear.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)
	} else {
		drawAgentArrow(img)
	}
	for i := range s.pixels {
		p := img.Pix[i*4:]
		s.pixels[i] = uint32(p[3])<<24 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
	}
	return true
}

func (o *overlay) present() bool {
	s := &o.surface
	size := winPoint{int32(s.width), int32(s.height)}
	origin := winPoint{}
	blend := [4]byte{0, 0, byte(o.alpha), 1} // AC_SRC_OVER, AC_SRC_ALPHA
	ok, _, _ := user32.NewProc("UpdateLayeredWindow").Call(o.hwnd, 0, 0, uintptr(unsafe.Pointer(&size)), s.dc, uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return ok != 0
}
func (o *overlay) showAt(x, y, w, h int) bool {
	if o.hwnd == 0 || !o.prepare(w, h) || !o.present() {
		return false
	}
	ok, _, _ := procSetWindowPos.Call(o.hwnd, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, 0x51) // NOSIZE | NOACTIVATE | SHOWWINDOW
	return ok != 0
}
