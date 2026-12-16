//go:build !windows && !darwin

package desktop

// Outside Windows the foreground window is not tracked yet: activeWindow
// reports none, so restoreFocus leaves focus where it is.
// TODO(mac): frontmost app pid and activation through macdesk.
func activeWindow() target { return target{} }
func owner(uintptr) uint32 { return 0 }
func activate(uintptr)     {}
