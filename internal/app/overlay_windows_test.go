package app

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestNativeOverlays(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	stopped := false
	for _, stop := range []func(){nil, func() { stopped = true }} {
		o := newOverlay(96, stop)
		if o.hwnd == 0 {
			t.Fatal("could not create layered window")
		}
		defer o.destroy()
		var affinity uint32
		ok, _, _ := user32.NewProc("GetWindowDisplayAffinity").Call(o.hwnd, uintptr(unsafe.Pointer(&affinity)))
		t.Logf("display affinity ok=%d value=%#x", ok, affinity)
		ex, _, _ := user32.NewProc("GetWindowLongW").Call(o.hwnd, ^uintptr(19))
		if ex&0x08080088 != 0x08080088 || (ex&32 != 0) != (stop == nil) {
			t.Fatalf("wrong extended styles %x", ex)
		}
		if stop == nil {
			if o.proc(o.hwnd, 0x84, 0, 0) != ^uintptr(0) {
				t.Fatal("not click through")
			}
		} else {
			o.proc(o.hwnd, 0x201, 0, 10<<16|10)
			if !stopped {
				t.Fatal("close target")
			}
		}
	}
}
