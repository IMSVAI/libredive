package macdesk

import (
	"errors"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Frontmost app lookup and activation through AppKit's NSWorkspace and
// NSRunningApplication, for restoring focus after an approval prompt.
var (
	appKitOnce sync.Once
	appKitErr  error
)

func loadAppKit() error {
	appKitOnce.Do(func() {
		_, appKitErr = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	})
	return appKitErr
}

// App is a running application.
type App struct {
	PID      int32
	BundleID string // empty for processes without a bundle
}

func goString(nsString objc.ID) string {
	if nsString == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](nsString, objc.RegisterName("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// Frontmost returns the app that has keyboard focus.
func Frontmost() (App, error) {
	if err := loadAppKit(); err != nil {
		return App{}, err
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	app := ws.Send(objc.RegisterName("frontmostApplication"))
	if app == 0 {
		return App{}, errors.New("no frontmost application")
	}
	return App{
		PID:      objc.Send[int32](app, objc.RegisterName("processIdentifier")),
		BundleID: goString(app.Send(objc.RegisterName("bundleIdentifier"))),
	}, nil
}

// activateIgnoringOtherApps is NSApplicationActivateIgnoringOtherApps. It
// has no effect from macOS 14, where activation is cooperative; it still
// helps on earlier systems.
const activateIgnoringOtherApps = 1 << 1

// Activate brings the app with pid to the front. It reports false when the
// app is gone or macOS declined (macOS 14+ may decline when Libredive is
// not itself active).
func Activate(pid int32) bool {
	if pid <= 0 || loadAppKit() != nil {
		return false
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	app := objc.ID(objc.GetClass("NSRunningApplication")).Send(objc.RegisterName("runningApplicationWithProcessIdentifier:"), pid)
	if app == 0 {
		return false
	}
	return objc.Send[bool](app, objc.RegisterName("activateWithOptions:"), uint(activateIgnoringOtherApps))
}
