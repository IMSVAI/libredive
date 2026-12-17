package macdesk

import (
	"strings"
	"testing"
)

func TestDisplays(t *testing.T) {
	ids, err := activeDisplays()
	if err != nil {
		t.Skip(err) // no window server session
	}
	if !cgDisplayIsMain(ids[0]) {
		t.Fatal("main display must be index 0")
	}
	if err := SelectDisplay(len(ids)); err == nil {
		t.Fatal("selected a display past the end")
	}
	if err := SelectDisplay(0); err != nil || SelectedID() != ids[0] {
		t.Fatal(err)
	}
	// A display that went away falls back to the main one, and says so once.
	selected.Store(0xdead)
	d, err := currentDisplay()
	if err != nil || d.id != ids[0] {
		t.Fatal(d, err)
	}
	if n := DisplayNotice(); !strings.Contains(n, "no longer connected") {
		t.Fatalf("notice %q", n)
	}
	if DisplayNotice() != "" || selected.Load() != 0 {
		t.Fatal("notice must be reported once and the selection reset")
	}
	if len(ids) > 1 {
		if err := SelectDisplay(1); err != nil || SelectedID() != ids[1] {
			t.Fatal(err)
		}
		if !strings.Contains(DisplaySummary(), "1: ") {
			t.Fatal(DisplaySummary())
		}
		SelectDisplay(0)
	}
}

// TestStream needs Screen Recording for the test binary; it is skipped
// otherwise. It checks the cache answers and the stream stops cleanly.
func TestStream(t *testing.T) {
	st, err := Permissions()
	if err != nil || !st.ScreenRecording {
		t.Skip("Screen Recording is not allowed for this process")
	}
	d, err := currentDisplay()
	if err != nil {
		t.Fatal(err)
	}
	if c := cacheFor(d); c != nil {
		t.Fatal("no stream should run before the first screenshot")
	}
	for i := 0; i < 50 && cacheFor(d) == nil; i++ {
		captureOnce(d, 0) // what Capture does meanwhile
	}
	c := cacheFor(d)
	if c == nil {
		t.Fatal("stream did not start")
	}
	img, ok := c.frame(5_000_000_000)
	if !ok || img.Rect.Dx() != d.pw {
		t.Fatal("no frame", ok)
	}
	StopStream()
	cacheMu.Lock()
	left := cache
	cacheMu.Unlock()
	if left != nil || c.buf != 0 {
		t.Fatal("stream not released")
	}
}
