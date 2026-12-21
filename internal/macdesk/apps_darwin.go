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

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func responds(id objc.ID, name string) bool {
	return id != 0 && objc.Send[bool](id, sel("respondsToSelector:"), sel(name))
}

// cooperative reports whether this macOS has cooperative activation
// (macOS 14+): an app hands activation to another instead of taking it.
func cooperative(target objc.ID) bool {
	return responds(target, "activateFromApplication:options:")
}

// Activate brings the app with pid to the front. It reports false when the
// app is gone or macOS declined.
//
// On macOS 14+ activation is cooperative: Libredive, active after the
// person answered its prompt, yields activation to the app and that app is
// activated from Libredive. Earlier systems take activation directly.
// Call it from the app process, not from a helper without a window.
func Activate(pid int32) bool {
	if pid <= 0 || loadAppKit() != nil {
		return false
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	app := objc.ID(objc.GetClass("NSRunningApplication")).Send(sel("runningApplicationWithProcessIdentifier:"), pid)
	if app == 0 {
		return false
	}
	if !cooperative(app) {
		return objc.Send[bool](app, sel("activateWithOptions:"), uint(activateIgnoringOtherApps))
	}
	self := objc.ID(objc.GetClass("NSRunningApplication")).Send(sel("currentApplication"))
	nsApp := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	if responds(nsApp, "yieldActivationToApplication:") {
		// NSApp belongs to the main thread; wait so the yield precedes the
		// activation request below.
		nsApp.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("yieldActivationToApplication:"), app, true)
	}
	return objc.Send[bool](app, sel("activateFromApplication:options:"), self, uint(0))
}
