package desktop

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	foreground    = user32.NewProc("GetForegroundWindow")
	setForeground = user32.NewProc("SetForegroundWindow")
	windowOwner   = user32.NewProc("GetWindowThreadProcessId")
)

func owner(hwnd uintptr) uint32 {
	var pid uint32
	windowOwner.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}
func activeWindow() target {
	h, _, _ := foreground.Call()
	return target{h, owner(h)}
}
func activate(hwnd uintptr) { setForeground.Call(hwnd) }
