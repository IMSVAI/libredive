package macdesk

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/image/draw"
)

// In-process ScreenCaptureKit screenshot, ported from imrs
// capture_darwin.go. SCScreenshotManager captureImageInRect: needs macOS
// 15.2; earlier systems use /usr/sbin/screencapture.
var (
	sckOnce     sync.Once
	captureRect func(objc.ID, objc.SEL, cgRect, objc.Block)
	manager     objc.ID
	captureSEL  objc.SEL

	cgColorSpaceCreateDeviceRGB func() uintptr
	cgBitmapContextCreate       func(data unsafe.Pointer, w, h, bits, row uintptr, space uintptr, info uint32) uintptr
	cgContextDrawImage          func(ctx uintptr, rect cgRect, img uintptr)
	cgColorSpaceRelease         func(space uintptr)
	cgContextRelease            func(ctx uintptr)
)

func initScreenCaptureKit() {
	if load() != nil {
		return
	}
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cg, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgBitmapContextCreate, cg, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cgContextDrawImage, cg, "CGContextDrawImage")
	purego.RegisterLibFunc(&cgColorSpaceRelease, cg, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cgContextRelease, cg, "CGContextRelease")
	if _, err := purego.Dlopen("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		return
	}
	manager = objc.ID(objc.GetClass("SCScreenshotManager"))
	captureSEL = objc.RegisterName("captureImageInRect:completionHandler:")
	if manager == 0 || !objc.Send[bool](manager, objc.RegisterName("respondsToSelector:"), captureSEL) {
		return
	}
	purego.RegisterLibFunc(&captureRect, purego.RTLD_DEFAULT, "objc_msgSend")
}

// capture returns the main display at its pixel size.
func capture(timeout time.Duration) (*image.RGBA, error) {
	if err := usable(); err != nil {
		return nil, err
	}
	if !cgPreflightScreenCaptureAccess() {
		return nil, PermissionError(ScreenRecording)
	}
	d, err := currentDisplay()
	if err != nil {
		return nil, err
	}
	// The newest streamed frame when it is current; the first screenshot,
	// and any while the stream starts, are taken directly.
	if c := cacheFor(d); c != nil {
		if img, ok := c.frame(timeout); ok {
			return img, nil
		}
	}
	return captureOnce(d, timeout)
}

// captureOnce takes one screenshot of d.
func captureOnce(d display, timeout time.Duration) (*image.RGBA, error) {
	sckOnce.Do(initScreenCaptureKit)
	if captureRect == nil {
		return captureCommand(d)
	}
	type shot struct {
		img *image.RGBA
		err error
	}
	done := make(chan shot, 1)
	block := objc.NewBlock(func(_ objc.Block, cgImage uintptr, _ objc.ID) {
		img, err := draw32(cgImage, d.pw, d.ph)
		done <- shot{img, err}
	})
	defer block.Release()
	captureRect(manager, captureSEL, d.bounds, block)
	select {
	case r := <-done:
		return r.img, r.err
	case <-time.After(max(timeout, 15*time.Second)):
		return nil, errors.New("ScreenCaptureKit did not return a screenshot")
	}
}

// draw32 copies a CGImage into Go memory as RGBA at w×h. It must run while
// the completion handler still owns the image.
func draw32(cgImage uintptr, w, h int) (*image.RGBA, error) {
	if cgImage == 0 {
		return nil, errors.New("ScreenCaptureKit did not capture the display (is the screen locked or asleep?)")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	space := cgColorSpaceCreateDeviceRGB()
	if space == 0 {
		return nil, errors.New("could not create a color space")
	}
	defer cgColorSpaceRelease(space)
	// kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big: R,G,B,A
	// bytes, which is image.RGBA's layout.
	ctx := cgBitmapContextCreate(unsafe.Pointer(&img.Pix[0]), uintptr(w), uintptr(h), 8, uintptr(img.Stride), space, 1|4<<12)
	if ctx == 0 {
		return nil, errors.New("could not create a bitmap context")
	}
	cgContextDrawImage(ctx, cgRect{Size: cgSize{float64(w), float64(h)}}, cgImage)
	cgContextRelease(ctx)
	runtime.KeepAlive(img)
	return img, nil
}

// captureCommand keeps imrs's fallback for macOS before 15.2.
func captureCommand(d display) (*image.RGBA, error) {
	dir, err := os.MkdirTemp("", "libredive-shot-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "screen.png")
	// -D counts displays from 1, main first, as activeDisplays does.
	if out, err := exec.Command("/usr/sbin/screencapture", "-x", "-D", strconv.Itoa(d.index+1), "-t", "png", path).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("screencapture failed: %v %s", err, out)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("screencapture made no picture (the screen may be locked)")
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(image.Rect(0, 0, d.pw, d.ph))
	draw.BiLinear.Scale(dst, dst.Rect, src, src.Bounds(), draw.Src, nil)
	return dst, nil
}
