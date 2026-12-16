package macdesk

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"

	"github.com/ebitengine/purego"
)

// CoreGraphics through purego: no cgo. Ported from imrs screen_darwin.go.
var (
	cgOnce  sync.Once
	cgError error

	cgMainDisplayID                 func() uint32
	cgDisplayBounds                 func(display uint32) cgRect
	cgDisplayCopyDisplayMode        func(display uint32) uintptr
	cgDisplayModeGetPixelWidth      func(mode uintptr) uintptr
	cgDisplayModeGetPixelHeight     func(mode uintptr) uintptr
	cgDisplayModeRelease            func(mode uintptr)
	cgPreflightScreenCaptureAccess  func() bool
	cgRequestScreenCaptureAccess    func() bool
	cgPreflightPostEventAccess      func() bool
	cgRequestPostEventAccess        func() bool
	cgPreflightListenEventAccess    func() bool
	cgRequestListenEventAccess      func() bool
	cgEventCreate                   func(source uintptr) uintptr
	cgEventGetLocation              func(event uintptr) cgPoint
	cgEventCreateMouseEvent         func(source uintptr, kind uint32, at cgPoint, button uint32) uintptr
	cgEventCreateKeyboardEvent      func(source uintptr, key uint16, down bool) uintptr
	cgEventCreateScrollWheelEvent2  func(source uintptr, units uint32, count uint32, wheel1, wheel2, wheel3 int32) uintptr
	cgEventKeyboardSetUnicodeString func(event uintptr, length uintptr, units *uint16)
	cgEventSetFlags                 func(event uintptr, flags uint64)
	cgEventSetIntegerValueField     func(event uintptr, field uint32, value int64)
	cgEventGetIntegerValueField     func(event uintptr, field uint32) int64
	cgEventPost                     func(tap uint32, event uintptr)
	cgSessionCopyCurrentDictionary  func() uintptr

	cfRelease                 func(object uintptr)
	cfStringCreateWithCString func(alloc uintptr, s string, encoding uint32) uintptr
	cfDictionaryGetValue      func(dict, key uintptr) uintptr
	cfBooleanGetValue         func(b uintptr) bool
)

type cgPoint struct{ X, Y float64 }
type cgSize struct{ Width, Height float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

const cfUTF8 = 0x08000100

func load() error {
	cgOnce.Do(func() {
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			cgError = fmt.Errorf("cannot load CoreGraphics: %w", err)
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			cgError = fmt.Errorf("cannot load CoreFoundation: %w", err)
			return
		}
		for name, fn := range map[string]any{
			"CGMainDisplayID": &cgMainDisplayID, "CGDisplayBounds": &cgDisplayBounds,
			"CGDisplayCopyDisplayMode": &cgDisplayCopyDisplayMode, "CGDisplayModeGetPixelWidth": &cgDisplayModeGetPixelWidth,
			"CGDisplayModeGetPixelHeight": &cgDisplayModeGetPixelHeight, "CGDisplayModeRelease": &cgDisplayModeRelease,
			"CGPreflightScreenCaptureAccess": &cgPreflightScreenCaptureAccess, "CGRequestScreenCaptureAccess": &cgRequestScreenCaptureAccess,
			"CGPreflightPostEventAccess": &cgPreflightPostEventAccess, "CGRequestPostEventAccess": &cgRequestPostEventAccess,
			"CGPreflightListenEventAccess": &cgPreflightListenEventAccess, "CGRequestListenEventAccess": &cgRequestListenEventAccess,
			"CGEventCreate": &cgEventCreate, "CGEventGetLocation": &cgEventGetLocation,
			"CGEventCreateMouseEvent": &cgEventCreateMouseEvent, "CGEventCreateKeyboardEvent": &cgEventCreateKeyboardEvent,
			"CGEventCreateScrollWheelEvent2": &cgEventCreateScrollWheelEvent2, "CGEventKeyboardSetUnicodeString": &cgEventKeyboardSetUnicodeString,
			"CGEventSetFlags": &cgEventSetFlags, "CGEventSetIntegerValueField": &cgEventSetIntegerValueField,
			"CGEventGetIntegerValueField": &cgEventGetIntegerValueField, "CGEventPost": &cgEventPost,
			"CGSessionCopyCurrentDictionary": &cgSessionCopyCurrentDictionary,
		} {
			purego.RegisterLibFunc(fn, cg, name)
		}
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfDictionaryGetValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&cfBooleanGetValue, cf, "CFBooleanGetValue")
	})
	return cgError
}

// Load binds the frameworks; other packages (escwatch) share them.
func Load() error { return load() }

// Permission names one macOS privacy (TCC) permission.
type Permission string

const (
	ScreenRecording Permission = "screen-recording"
	Accessibility   Permission = "accessibility"
	InputMonitoring Permission = "input-monitoring"
)

// Settings panes where each permission is turned on.
var panes = map[Permission]string{
	ScreenRecording: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture",
	Accessibility:   "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
	InputMonitoring: "x-apple.systempreferences:com.apple.preference.security?Privacy_ListenEvent",
}

var labels = map[Permission]string{
	ScreenRecording: "Screen & System Audio Recording (Screen Recording before macOS 15)",
	Accessibility:   "Accessibility",
	InputMonitoring: "Input Monitoring",
}

var uses = map[Permission]string{
	ScreenRecording: "see the screen",
	Accessibility:   "control the mouse and keyboard",
	InputMonitoring: "notice Esc pressed twice to stop the agent",
}

// PermissionError says what is missing and where the person at the Mac
// turns it on. macOS keeps a process's answer, so Libredive must be
// restarted after the permission is turned on.
func PermissionError(p Permission) error {
	return fmt.Errorf("macOS has not let Libredive %s. On this Mac, open System Settings > Privacy & Security > %s, turn on Libredive, then quit and reopen Libredive. Ask the person at the Mac; an agent cannot turn it on", uses[p], labels[p])
}

// Status reports each permission without prompting.
type Status struct {
	ScreenRecording, Accessibility, InputMonitoring bool
}

// Permissions checks the current process's permissions without prompting.
func Permissions() (Status, error) {
	if err := load(); err != nil {
		return Status{}, err
	}
	return Status{cgPreflightScreenCaptureAccess(), cgPreflightPostEventAccess(), cgPreflightListenEventAccess()}, nil
}

// RequestPermissions shows macOS's own prompt for each missing permission
// (only the first time for a given app) and returns the status afterwards.
func RequestPermissions() (Status, error) {
	s, err := Permissions()
	if err != nil {
		return s, err
	}
	if !s.ScreenRecording {
		s.ScreenRecording = cgRequestScreenCaptureAccess()
	}
	if !s.Accessibility {
		s.Accessibility = cgRequestPostEventAccess()
	}
	if !s.InputMonitoring {
		s.InputMonitoring = cgRequestListenEventAccess()
	}
	return s, nil
}

// OpenSettings opens System Settings at the pane for p.
func OpenSettings(p Permission) error {
	pane, ok := panes[p]
	if !ok {
		return errors.New("unknown permission")
	}
	return exec.Command("/usr/bin/open", pane).Run()
}

// sessionState reads the login session: no session means no screen to
// use (for example over ssh before anyone logs in at the Mac).
func sessionState() (locked bool, err error) {
	dict := cgSessionCopyCurrentDictionary()
	if dict == 0 {
		return false, errors.New("this process has no screen session; someone must be logged in at the Mac")
	}
	defer cfRelease(dict)
	key := cfStringCreateWithCString(0, "CGSSessionScreenIsLocked", cfUTF8)
	if key == 0 {
		return false, nil
	}
	defer cfRelease(key)
	v := cfDictionaryGetValue(dict, key)
	return v != 0 && cfBooleanGetValue(v), nil
}

var errLocked = errors.New("the Mac's screen is locked; ask the person at the Mac to unlock it, then try again")

// usable fails when the screen is locked or absent. Nothing is cached, so
// the next call works as soon as the Mac is unlocked.
func usable() error {
	if err := load(); err != nil {
		return err
	}
	locked, err := sessionState()
	if err != nil {
		return err
	}
	if locked {
		return errLocked
	}
	return nil
}

// display is the main display's geometry: bounds in global points and the
// size in pixels (twice the points on Retina).
type display struct {
	bounds cgRect
	pw, ph int
}

func mainDisplay() (display, error) {
	if err := load(); err != nil {
		return display{}, err
	}
	id := cgMainDisplayID()
	d := display{bounds: cgDisplayBounds(id)}
	if mode := cgDisplayCopyDisplayMode(id); mode != 0 {
		d.pw, d.ph = int(cgDisplayModeGetPixelWidth(mode)), int(cgDisplayModeGetPixelHeight(mode))
		cgDisplayModeRelease(mode)
	}
	if d.pw <= 0 || d.ph <= 0 {
		d.pw, d.ph = int(d.bounds.Size.Width+0.5), int(d.bounds.Size.Height+0.5)
	}
	if d.pw <= 0 || d.ph <= 0 || d.bounds.Size.Width <= 0 {
		return d, errors.New("this session has no screen")
	}
	return d, nil
}

// point converts display pixels to global points at the pixel's centre.
func (d display) point(x, y int) cgPoint {
	return cgPoint{
		X: d.bounds.Origin.X + (float64(x)+0.5)*d.bounds.Size.Width/float64(d.pw),
		Y: d.bounds.Origin.Y + (float64(y)+0.5)*d.bounds.Size.Height/float64(d.ph),
	}
}

// pixel converts global points to display pixels.
func (d display) pixel(p cgPoint) (int, int) {
	return int((p.X - d.bounds.Origin.X) * float64(d.pw) / d.bounds.Size.Width),
		int((p.Y - d.bounds.Origin.Y) * float64(d.ph) / d.bounds.Size.Height)
}

// CursorPixels returns the cursor in a w×h picture of the main display.
func CursorPixels(w, h int) (int, int, bool) {
	d, err := mainDisplay()
	if err != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	e := cgEventCreate(0)
	if e == 0 {
		return 0, 0, false
	}
	p := cgEventGetLocation(e)
	cfRelease(e)
	x, y := d.pixel(p)
	x, y = x*w/d.pw, y*h/d.ph
	return x, y, x >= 0 && y >= 0 && x < w && y < h
}

// PixelsToPoints maps (x, y) in a w×h picture of the main display to
// global points, where AppKit draws.
func PixelsToPoints(x, y, w, h int) (int, int) {
	d, err := mainDisplay()
	if err != nil || w <= 0 || h <= 0 {
		return x, y
	}
	p := d.point(x*d.pw/w, y*d.ph/h)
	return int(p.X), int(p.Y)
}
