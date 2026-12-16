package desktop

import "github.com/IMSVAI/libredive/internal/macdesk"

// On macOS the "window" is the frontmost application, kept as its pid.
func activeWindow() target {
	app, err := macdesk.Frontmost()
	if err != nil || app.PID <= 0 {
		return target{}
	}
	return target{uintptr(app.PID), uint32(app.PID)}
}

func owner(window uintptr) uint32 { return uint32(window) }

// activate asks the app to come forward; macOS 14+ may decline, and
// restoreFocus then reports the editor was not refocused.
func activate(window uintptr) { macdesk.Activate(int32(window)) }
