package macdesk

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSmoke touches the real Mac: run with LIBREDIVE_SMOKE=<output dir>.
// It reads permissions without prompting, captures once when Screen
// Recording is already allowed, and posts no input.
func TestSmoke(t *testing.T) {
	out := os.Getenv("LIBREDIVE_SMOKE")
	if out == "" {
		t.Skip("set LIBREDIVE_SMOKE to an output directory")
	}
	st, err := Permissions()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("permissions: %+v", st)
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	w, h := s.Size()
	d, _ := currentDisplay()
	t.Logf("display in use: %dx%d px, bounds %+v", w, h, d.bounds)
	t.Logf("summary: %q", DisplaySummary())
	locked, err := sessionState()
	t.Logf("locked=%v err=%v", locked, err)
	x, y, ok := CursorPixels(w, h)
	px, py := PixelsToPoints(0, x, y, w, h)
	t.Logf("cursor px=(%d,%d) ok=%v -> points (%d,%d)", x, y, ok, px, py)
	if !st.ScreenRecording {
		_, err := s.Capture(time.Second)
		t.Logf("capture without permission: %v", err)
		return
	}
	start := time.Now()
	img, err := s.Capture(10 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("captured %v in %v", img.Rect, time.Since(start))
	f, err := os.Create(filepath.Join(out, "smoke.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}
