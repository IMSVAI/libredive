package mcp

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/IMSVAI/libredive/internal/rfb"
)

// fakeScreen is a two-display screen for the shared tool logic.
type fakeScreen struct {
	display int
	notice  string
}

func (f *fakeScreen) Size() (int, int) { return 200, 100 }
func (f *fakeScreen) Capture(time.Duration) (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, 200, 100)), nil
}
func (f *fakeScreen) Glide(int, int, int, int, func(int, int)) error { return nil }
func (f *fakeScreen) Click(int, int, byte, int, []uint32) error      { return nil }
func (f *fakeScreen) Scroll(int, int, string, int) error             { return nil }
func (f *fakeScreen) TapKeys([]uint32) error                         { return nil }
func (f *fakeScreen) SendKeys([]rfb.KeyStroke, time.Duration) error  { return nil }
func (f *fakeScreen) ReadClipboard() (string, error)                 { return "", nil }
func (f *fakeScreen) SetClipboard(string) error                      { return nil }
func (f *fakeScreen) Err() error                                     { return nil }
func (f *fakeScreen) Close() error                                   { return nil }
func (f *fakeScreen) DragWithProgress(int, int, int, int, byte, int, time.Duration, func(int, int)) error {
	return nil
}
func (f *fakeScreen) SelectDisplay(i int) error {
	if i > 1 {
		return errors.New("no such display")
	}
	f.display = i
	return nil
}
func (f *fakeScreen) DisplaySummary() string { return "Displays 0 main, 1." }
func (f *fakeScreen) DisplayNotice() string  { n := f.notice; f.notice = ""; return n }
func (f *fakeScreen) DisplayID() uint32      { return uint32(f.display) }

func TestDisplaySelection(t *testing.T) {
	t.Setenv("LIBREDIVE_STATE", t.TempDir())
	f := &fakeScreen{}
	d := &desktop{c: f}
	out, err := d.call("screenshot", object{"display": float64(1)})
	if err != nil || f.display != 1 || !strings.HasSuffix(out[0]["text"].(string), "Displays 0 main, 1.") {
		t.Fatal(out, err, f.display)
	}
	if _, err := d.call("screenshot", object{"display": float64(2)}); err == nil || f.display != 1 {
		t.Fatal("bad display accepted", err)
	}
	f.notice = "display lost"
	out, err = d.call("click", object{"x": float64(1), "y": float64(1)})
	if err != nil || out[0]["text"] != "display lost" || out[1]["text"] != "OK" {
		t.Fatal(out, err)
	}
	if d.last.Display != 1 {
		t.Fatal("overlay event lacks the display", d.last)
	}
}

func TestDisplayArgumentOnlyWhereSupported(t *testing.T) {
	props := tools()[0]["inputSchema"].(object)["properties"].(object)
	if _, ok := props["display"]; ok != multiDisplay {
		t.Fatalf("display argument present=%v, multiDisplay=%v", ok, multiDisplay)
	}
}
