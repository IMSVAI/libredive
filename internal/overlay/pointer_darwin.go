package overlay

import "github.com/IMSVAI/libredive/internal/macdesk"

// Pointer returns the cursor location in pixels of the display in use,
// the same space as screenshots.
func Pointer(w, h int) (int, int, bool) {
	return macdesk.CursorPixels(w, h)
}

// Physical returns where to draw on macOS: global points, since AppKit
// windows are laid out in points rather than Retina pixels.
func (e Event) Physical() (int, int) {
	return macdesk.PixelsToPoints(e.Display, e.X, e.Y, e.Width, e.Height)
}
