package macdesk

import (
	"fmt"
	"image"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// Binding the framework, as in imrs, without asking for access.
func TestScreenCaptureKitBindings(t *testing.T) {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		t.Fatal(err)
	}
	var major, minor int
	fmt.Sscanf(version, "%d.%d", &major, &minor)
	sckOnce.Do(initScreenCaptureKit)
	if cgContextDrawImage == nil {
		t.Fatal("CoreGraphics drawing not bound")
	}
	if (major > 15 || major == 15 && minor >= 2) && captureRect == nil {
		t.Fatalf("ScreenCaptureKit screenshot API not loaded on macOS %s", version)
	}
}

// draw32 must give image.RGBA's byte order and scale to the asked size.
func TestDraw32(t *testing.T) {
	sckOnce.Do(initScreenCaptureKit)
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var createImage func(ctx uintptr) uintptr
	purego.RegisterLibFunc(&createImage, cg, "CGBitmapContextCreateImage")
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for i := 0; i < len(src.Pix); i += 4 {
		copy(src.Pix[i:], []byte{200, 100, 50, 255})
	}
	copy(src.Pix[0:], []byte{10, 20, 30, 255}) // top-left pixel differs
	space := cgColorSpaceCreateDeviceRGB()
	defer cgColorSpaceRelease(space)
	ctx := cgBitmapContextCreate(unsafe.Pointer(&src.Pix[0]), 4, 2, 8, uintptr(src.Stride), space, 1|4<<12)
	img := createImage(ctx)
	cgContextRelease(ctx)
	defer cfRelease(img)
	got, err := draw32(img, 8, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rect.Dx() != 8 || got.Rect.Dy() != 4 {
		t.Fatal(got.Rect)
	}
	if c := got.RGBAAt(0, 0); c.R != 10 || c.G != 20 || c.B != 30 || c.A != 255 {
		t.Fatalf("top-left %v: image flipped or channels swapped", c)
	}
	if c := got.RGBAAt(7, 3); c.R != 200 || c.G != 100 || c.B != 50 {
		t.Fatalf("bottom-right %v", c)
	}
}
