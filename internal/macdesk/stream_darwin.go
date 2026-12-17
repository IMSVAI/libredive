package macdesk

import (
	"errors"
	"image"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/image/draw"
)

// A latest-frame cache for screenshots. After the first screenshot an
// SCStream on the display in use keeps only its newest frame, so the next
// screenshot can answer without a fresh capture. Frames stay in this
// process: nothing is streamed to a model. The stream stops after a minute
// without screenshots, and when the display changes.
//
// SCStream sends a frame only when the screen changes. A cached frame is
// therefore current unless input was just sent; Capture then waits for the
// screen to settle and for any frame that follows.

const (
	streamInterval = 100 * time.Millisecond // at most 10 frames a second
	streamIdle     = time.Minute
	inputSettle    = 200 * time.Millisecond
	ownBundle      = "kr.co.imsvai.libredive" // Libredive.app and its helpers
)

// lastInput is when this package last posted an input event (UnixNano).
var lastInput atomic.Int64

type cmTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

var (
	streamOnce sync.Once
	streamErr  error

	dispatchQueueCreate func(label string, attr uintptr) uintptr
	sampleImageBuffer   func(sample uintptr) uintptr
	pixelBufferRetain   func(buf uintptr) uintptr
	pixelBufferRelease  func(buf uintptr)
	pixelBufferLock     func(buf uintptr, flags uint64) int32
	pixelBufferUnlock   func(buf uintptr, flags uint64) int32
	pixelBufferBase     func(buf uintptr) unsafe.Pointer
	pixelBufferRowBytes func(buf uintptr) uintptr
	pixelBufferWidth    func(buf uintptr) uintptr
	pixelBufferHeight   func(buf uintptr) uintptr
	pixelBufferFormat   func(buf uintptr) uint32
	sendFrameInterval   func(objc.ID, objc.SEL, cmTime)
	sendAddOutput       func(objc.ID, objc.SEL, objc.ID, int, uintptr, uintptr) bool
	streamQueue         uintptr
	streamOutput        objc.ID

	cacheMu sync.Mutex
	cache   *frameCache // the running stream, if any
)

func initStream() error {
	streamOnce.Do(func() {
		sckOnce.Do(initScreenCaptureKit)
		if manager == 0 || objc.GetClass("SCStream") == 0 {
			streamErr = errors.New("ScreenCaptureKit streams are unavailable")
			return
		}
		libs := map[string]uintptr{}
		for name, path := range map[string]string{
			"cm":  "/System/Library/Frameworks/CoreMedia.framework/CoreMedia",
			"cv":  "/System/Library/Frameworks/CoreVideo.framework/CoreVideo",
			"sys": "/usr/lib/libSystem.B.dylib",
		} {
			h, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				streamErr = err
				return
			}
			libs[name] = h
		}
		purego.RegisterLibFunc(&dispatchQueueCreate, libs["sys"], "dispatch_queue_create")
		purego.RegisterLibFunc(&sampleImageBuffer, libs["cm"], "CMSampleBufferGetImageBuffer")
		for name, fn := range map[string]any{
			"CVPixelBufferRetain": &pixelBufferRetain, "CVPixelBufferRelease": &pixelBufferRelease,
			"CVPixelBufferLockBaseAddress": &pixelBufferLock, "CVPixelBufferUnlockBaseAddress": &pixelBufferUnlock,
			"CVPixelBufferGetBaseAddress": &pixelBufferBase, "CVPixelBufferGetBytesPerRow": &pixelBufferRowBytes,
			"CVPixelBufferGetWidth": &pixelBufferWidth, "CVPixelBufferGetHeight": &pixelBufferHeight,
			"CVPixelBufferGetPixelFormatType": &pixelBufferFormat,
		} {
			purego.RegisterLibFunc(fn, libs["cv"], name)
		}
		purego.RegisterLibFunc(&sendFrameInterval, purego.RTLD_DEFAULT, "objc_msgSend")
		purego.RegisterLibFunc(&sendAddOutput, purego.RTLD_DEFAULT, "objc_msgSend")
		var protocols []*objc.Protocol
		if p := objc.GetProtocol("SCStreamOutput"); p != nil {
			protocols = append(protocols, p)
		}
		class, err := objc.RegisterClass("LibrediveStreamOutput", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
			{Cmd: objc.RegisterName("stream:didOutputSampleBuffer:ofType:"), Fn: onSample},
		})
		if err != nil {
			streamErr = err
			return
		}
		streamOutput = objc.ID(class).Send(objc.RegisterName("new"))
		streamQueue = dispatchQueueCreate("libredive.screen", 0)
	})
	return streamErr
}

type frameCache struct {
	id      uint32
	w, h    int
	stream  objc.ID
	mu      sync.Mutex
	buf     uintptr // the newest CVPixelBuffer, retained
	at      time.Time
	changed chan struct{}
	idle    *time.Timer
	stopped bool
}

// onSample runs on the stream's dispatch queue for every new frame.
func onSample(_ objc.ID, _ objc.SEL, stream objc.ID, sample uintptr, kind int) {
	if kind != 0 || sample == 0 { // SCStreamOutputTypeScreen
		return
	}
	cacheMu.Lock()
	c := cache
	cacheMu.Unlock()
	if c == nil || c.stream != stream {
		return
	}
	buf := sampleImageBuffer(sample)
	if buf == 0 {
		return // an idle or blank status frame carries no image
	}
	pixelBufferRetain(buf)
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		pixelBufferRelease(buf)
		return
	}
	if c.buf != 0 {
		pixelBufferRelease(c.buf)
	}
	c.buf, c.at = buf, time.Now()
	close(c.changed)
	c.changed = make(chan struct{})
	c.mu.Unlock()
}

// withPool runs fn on one OS thread inside an autorelease pool.
func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	fn()
}

func nsStr(s string) objc.ID {
	b := append([]byte(s), 0)
	id := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), unsafe.Pointer(&b[0]))
	runtime.KeepAlive(b)
	return id
}

func items(array objc.ID) []objc.ID {
	n := objc.Send[uint](array, objc.RegisterName("count"))
	out := make([]objc.ID, n)
	for i := range out {
		out[i] = array.Send(objc.RegisterName("objectAtIndex:"), uint(i))
	}
	return out
}

// newFilter builds a content filter for display id that leaves out
// Libredive's overlay windows (the agent pointer, bubbles, badge), as
// WDA_EXCLUDEFROMCAPTURE does on Windows. Its main window stays visible.
func newFilter(id uint32) (objc.ID, error) {
	type result struct {
		filter objc.ID
		err    error
	}
	done := make(chan result, 1)
	block := objc.NewBlock(func(_ objc.Block, content objc.ID, failure objc.ID) {
		if content == 0 {
			done <- result{err: errors.New("ScreenCaptureKit listed no shareable content")}
			return
		}
		var target objc.ID
		for _, d := range items(content.Send(objc.RegisterName("displays"))) {
			if objc.Send[uint32](d, objc.RegisterName("displayID")) == id {
				target = d
			}
		}
		if target == 0 {
			done <- result{err: errors.New("the display is no longer available")}
			return
		}
		exclude := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
		for _, w := range items(content.Send(objc.RegisterName("windows"))) {
			app := w.Send(objc.RegisterName("owningApplication"))
			if app == 0 || objc.Send[int](w, objc.RegisterName("windowLayer")) == 0 {
				continue
			}
			bundle := app.Send(objc.RegisterName("bundleIdentifier"))
			if bundle != 0 && strings.HasPrefix(goString(bundle), ownBundle) {
				exclude.Send(objc.RegisterName("addObject:"), w)
			}
		}
		f := objc.ID(objc.GetClass("SCContentFilter")).Send(objc.RegisterName("alloc")).
			Send(objc.RegisterName("initWithDisplay:excludingWindows:"), target, exclude)
		done <- result{filter: f}
	})
	defer block.Release()
	objc.ID(objc.GetClass("SCShareableContent")).Send(objc.RegisterName("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"), false, true, block)
	select {
	case r := <-done:
		return r.filter, r.err
	case <-time.After(5 * time.Second):
		return 0, errors.New("ScreenCaptureKit did not list shareable content")
	}
}

func startStream(d display) (*frameCache, error) {
	if err := initStream(); err != nil {
		return nil, err
	}
	var c *frameCache
	var err error
	withPool(func() {
		var filter objc.ID
		if filter, err = newFilter(d.id); err != nil {
			return
		}
		defer filter.Send(objc.RegisterName("release"))
		config := objc.ID(objc.GetClass("SCStreamConfiguration")).Send(objc.RegisterName("new"))
		defer config.Send(objc.RegisterName("release"))
		config.Send(objc.RegisterName("setWidth:"), uint(d.pw))
		config.Send(objc.RegisterName("setHeight:"), uint(d.ph))
		sendFrameInterval(config, objc.RegisterName("setMinimumFrameInterval:"), cmTime{Value: int64(streamInterval / time.Millisecond), Timescale: 1000, Flags: 1})
		config.Send(objc.RegisterName("setPixelFormat:"), uint32(0x42475241)) // 'BGRA'
		config.Send(objc.RegisterName("setQueueDepth:"), 3)
		config.Send(objc.RegisterName("setShowsCursor:"), false)
		stream := objc.ID(objc.GetClass("SCStream")).Send(objc.RegisterName("alloc")).
			Send(objc.RegisterName("initWithFilter:configuration:delegate:"), filter, config, objc.ID(0))
		if stream == 0 {
			err = errors.New("could not create a screen stream")
			return
		}
		if !sendAddOutput(stream, objc.RegisterName("addStreamOutput:type:sampleHandlerQueue:error:"), streamOutput, 0, streamQueue, 0) {
			stream.Send(objc.RegisterName("release"))
			err = errors.New("could not attach to the screen stream")
			return
		}
		c = &frameCache{id: d.id, w: d.pw, h: d.ph, stream: stream, changed: make(chan struct{})}
		cacheMu.Lock()
		cache = c
		cacheMu.Unlock()
		started := make(chan error, 1)
		block := objc.NewBlock(func(_ objc.Block, failure objc.ID) {
			if failure != 0 {
				started <- errors.New(goString(failure.Send(objc.RegisterName("localizedDescription"))))
				return
			}
			started <- nil
		})
		defer block.Release()
		stream.Send(objc.RegisterName("startCaptureWithCompletionHandler:"), block)
		select {
		case err = <-started:
		case <-time.After(5 * time.Second):
			err = errors.New("the screen stream did not start")
		}
		if err != nil {
			c.stop()
			c = nil
		}
	})
	return c, err
}

// stop ends the stream and frees the cached frame.
func (c *frameCache) stop() {
	cacheMu.Lock()
	if cache == c {
		cache = nil
	}
	cacheMu.Unlock()
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	if c.idle != nil {
		c.idle.Stop()
	}
	if c.buf != 0 {
		pixelBufferRelease(c.buf)
		c.buf = 0
	}
	c.mu.Unlock()
	withPool(func() {
		c.stream.Send(objc.RegisterName("stopCaptureWithCompletionHandler:"), objc.ID(0))
		c.stream.Send(objc.RegisterName("release"))
	})
}

// StopStream ends any running stream (on Close, and in tests).
func StopStream() {
	cacheMu.Lock()
	c := cache
	cacheMu.Unlock()
	if c != nil {
		c.stop()
	}
}

var starting atomic.Bool

// cacheFor returns the running stream for d, or nil while none is ready;
// it starts one in the background and keeps it for streamIdle.
func cacheFor(d display) *frameCache {
	cacheMu.Lock()
	c := cache
	cacheMu.Unlock()
	if c != nil && (c.id != d.id || c.w != d.pw || c.h != d.ph) {
		c.stop() // another display or resolution
		c = nil
	}
	if c == nil {
		if starting.CompareAndSwap(false, true) {
			go func() {
				defer starting.Store(false)
				if c, err := startStream(d); err == nil {
					c.touch()
				}
			}()
		}
		return nil
	}
	c.touch()
	return c
}

func (c *frameCache) touch() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	if c.idle == nil {
		c.idle = time.AfterFunc(streamIdle, c.stop)
	} else {
		c.idle.Reset(streamIdle)
	}
}

// frame returns the cached frame once it can be trusted to show the
// screen after the last input, or false to take a fresh screenshot.
func (c *frameCache) frame(timeout time.Duration) (*image.RGBA, bool) {
	settle := time.Unix(0, lastInput.Load()).Add(inputSettle)
	now := time.Now()
	start := now
	if settle.After(now) {
		start = settle
	}
	deadline := start.Add(streamInterval + 50*time.Millisecond)
	if limit := now.Add(timeout); deadline.After(limit) {
		deadline = limit
	}
	for {
		c.mu.Lock()
		buf, at, changed, stopped := c.buf, c.at, c.changed, c.stopped
		if buf != 0 && (!at.Before(settle) || !time.Now().Before(deadline)) {
			// A frame after the input, or no change since: either is current.
			img, ok := copyFrame(buf, c.w, c.h)
			c.mu.Unlock()
			return img, ok
		}
		c.mu.Unlock()
		if stopped || !time.Now().Before(deadline) {
			return nil, false
		}
		select {
		case <-changed:
		case <-time.After(time.Until(deadline)):
		}
	}
}

// copyFrame converts a BGRA pixel buffer to RGBA at w×h.
func copyFrame(buf uintptr, w, h int) (*image.RGBA, bool) {
	if pixelBufferFormat(buf) != 0x42475241 || pixelBufferLock(buf, 1) != 0 {
		return nil, false
	}
	defer pixelBufferUnlock(buf, 1)
	bw, bh, row := int(pixelBufferWidth(buf)), int(pixelBufferHeight(buf)), int(pixelBufferRowBytes(buf))
	base := pixelBufferBase(buf)
	if base == nil || bw <= 0 || bh <= 0 {
		return nil, false
	}
	src := unsafe.Slice((*byte)(base), row*bh)
	img := image.NewRGBA(image.Rect(0, 0, bw, bh))
	bgraToRGBA(img.Pix, img.Stride, src, row, bw, bh)
	if bw == w && bh == h {
		return img, true
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Rect, img, img.Rect, draw.Src, nil)
	return dst, true
}
