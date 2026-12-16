package escwatch

import (
	"errors"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/IMSVAI/libredive/internal/macdesk"
	"github.com/ebitengine/purego"
)

// A listen-only CGEventTap on the session: it sees key presses but cannot
// change them, and needs Input Monitoring.
const (
	sessionEventTap = 1 // kCGSessionEventTap
	headInsert      = 0 // kCGHeadInsertEventTap
	listenOnly      = 1 // kCGEventTapOptionListenOnly
	eventKeyDown    = 10
	disabledTimeout = 0xFFFFFFFE
	disabledByInput = 0xFFFFFFFF
	fieldAutorepeat = 8  // kCGKeyboardEventAutorepeat
	fieldKeycode    = 9  // kCGKeyboardEventKeycode
	fieldUserData   = 42 // kCGEventSourceUserData
	escapeKeyCode   = 53
)

var (
	bindOnce sync.Once
	bindErr  error

	cgEventTapCreate            func(tap, place, options uint32, mask uint64, callback, user uintptr) uintptr
	cgEventTapEnable            func(tap uintptr, enable bool)
	cgEventGetIntegerValueField func(event uintptr, field uint32) int64
	cgPreflightListenEvent      func() bool
	cfMachPortCreateRunLoopSrc  func(alloc, port uintptr, order int) uintptr
	cfMachPortInvalidate        func(port uintptr)
	cfRunLoopGetCurrent         func() uintptr
	cfRunLoopAddSource          func(loop, source, mode uintptr)
	cfRunLoopRun                func()
	cfRunLoopStop               func(loop uintptr)
	cfRelease                   func(uintptr)
	commonModes                 uintptr

	callback uintptr

	// One watcher at a time; the callback reaches it through these.
	mu      sync.Mutex
	current *watcher
)

type watcher struct {
	tap  uintptr
	loop uintptr
	d    detector
	fire func()
}

func bind() error {
	bindOnce.Do(func() {
		if bindErr = macdesk.Load(); bindErr != nil {
			return
		}
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			bindErr = err
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			bindErr = err
			return
		}
		purego.RegisterLibFunc(&cgEventTapCreate, cg, "CGEventTapCreate")
		purego.RegisterLibFunc(&cgEventTapEnable, cg, "CGEventTapEnable")
		purego.RegisterLibFunc(&cgEventGetIntegerValueField, cg, "CGEventGetIntegerValueField")
		purego.RegisterLibFunc(&cgPreflightListenEvent, cg, "CGPreflightListenEventAccess")
		purego.RegisterLibFunc(&cfMachPortCreateRunLoopSrc, cf, "CFMachPortCreateRunLoopSource")
		purego.RegisterLibFunc(&cfMachPortInvalidate, cf, "CFMachPortInvalidate")
		purego.RegisterLibFunc(&cfRunLoopGetCurrent, cf, "CFRunLoopGetCurrent")
		purego.RegisterLibFunc(&cfRunLoopAddSource, cf, "CFRunLoopAddSource")
		purego.RegisterLibFunc(&cfRunLoopRun, cf, "CFRunLoopRun")
		purego.RegisterLibFunc(&cfRunLoopStop, cf, "CFRunLoopStop")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		sym, err := purego.Dlsym(cf, "kCFRunLoopCommonModes")
		if err != nil {
			bindErr = err
			return
		}
		commonModes = **(**uintptr)(unsafe.Pointer(&sym)) // the CFStringRef stored at the symbol
		callback = purego.NewCallback(onEvent)
	})
	return bindErr
}

// onEvent runs on the watcher's run loop thread; it must return quickly.
func onEvent(proxy uintptr, kind uint32, event uintptr, user uintptr) uintptr {
	mu.Lock()
	w := current
	mu.Unlock()
	if w == nil {
		return event
	}
	switch kind {
	case disabledTimeout, disabledByInput:
		// macOS turns a slow tap off; turn it back on.
		cgEventTapEnable(w.tap, true)
	case eventKeyDown:
		if cgEventGetIntegerValueField(event, fieldUserData) == macdesk.EventMarker {
			break // our own input, sent by the agent
		}
		if cgEventGetIntegerValueField(event, fieldAutorepeat) != 0 {
			break
		}
		esc := cgEventGetIntegerValueField(event, fieldKeycode) == escapeKeyCode
		if w.d.key(esc, time.Now()) {
			go w.fire()
		}
	}
	return event
}

// Start watches for Esc pressed twice within Window and calls onDouble.
// It fails with macdesk's guidance when Input Monitoring is off. Call the
// returned stop to end it; only one watcher runs at a time.
func Start(onDouble func()) (func(), error) {
	if onDouble == nil {
		return nil, errors.New("escwatch: nil callback")
	}
	if err := bind(); err != nil {
		return nil, err
	}
	if !cgPreflightListenEvent() {
		return nil, macdesk.PermissionError(macdesk.InputMonitoring)
	}
	mu.Lock()
	busy := current != nil
	mu.Unlock()
	if busy {
		return nil, errors.New("escwatch: already watching")
	}
	w := &watcher{fire: onDouble}
	started := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		w.tap = cgEventTapCreate(sessionEventTap, headInsert, listenOnly, 1<<eventKeyDown, callback, 0)
		if w.tap == 0 {
			started <- macdesk.PermissionError(macdesk.InputMonitoring)
			return
		}
		defer cfRelease(w.tap)
		src := cfMachPortCreateRunLoopSrc(0, w.tap, 0)
		if src == 0 {
			cfMachPortInvalidate(w.tap)
			started <- errors.New("escwatch: cannot create run loop source")
			return
		}
		defer cfRelease(src)
		w.loop = cfRunLoopGetCurrent()
		cfRunLoopAddSource(w.loop, src, commonModes)
		cgEventTapEnable(w.tap, true)
		mu.Lock()
		current = w
		mu.Unlock()
		started <- nil
		cfRunLoopRun()
		cgEventTapEnable(w.tap, false)
		cfMachPortInvalidate(w.tap)
	}()
	if err := <-started; err != nil {
		<-done
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			mu.Lock()
			current = nil
			mu.Unlock()
			cfRunLoopStop(w.loop)
			<-done
		})
	}, nil
}
