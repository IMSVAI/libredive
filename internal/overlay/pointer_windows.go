package overlay

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Pointer returns the initial physical cursor location in framebuffer pixels.
func Pointer(w, h int) (int, int, bool) {
	var pt struct{ X, Y int32 }
	ok, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetPhysicalCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	ox, oy := (Event{Width: w, Height: h}).Physical()
	x, y := int(pt.X)-ox, int(pt.Y)-oy
	return x, y, ok != 0 && x >= 0 && y >= 0 && x < w && y < h
}

// RFB begins at (0,0). A primary-only capture has no virtual offset.
func (e Event) Physical() (int, int) {
	metrics := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")
	get := func(k uintptr) int { v, _, _ := metrics.Call(k); return int(int32(v)) }
	if e.Width == get(78) && e.Height == get(79) {
		return e.X + get(76), e.Y + get(77)
	}
	return e.X, e.Y
}
