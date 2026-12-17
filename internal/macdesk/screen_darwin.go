package macdesk

import (
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/IMSVAI/libredive/internal/rfb"
)

// EventMarker is written into kCGEventSourceUserData of every event this
// package posts, so escwatch can tell them from the person's keys.
const EventMarker = 0x4c4452 // "LDR"

const (
	fieldClickState = 1  // kCGMouseEventClickState
	fieldUserData   = 42 // kCGEventSourceUserData
	hidEventTap     = 0  // kCGHIDEventTap
	scrollLine      = 1  // kCGScrollEventUnitLine
	linesPerNotch   = 3  // Windows' default wheel step
)

// Screen is the display in use (see SelectDisplay). It keeps no connection: every call checks
// the session, so a locked Mac recovers on the next call after unlock.
type Screen struct{ flags uint64 }

// Open checks that the frameworks load and a screen session exists.
func Open() (*Screen, error) {
	if err := load(); err != nil {
		return nil, err
	}
	if _, err := currentDisplay(); err != nil {
		return nil, err
	}
	return &Screen{}, nil
}

func (*Screen) Err() error   { return nil }
func (*Screen) Close() error { StopStream(); return nil }

// Size is the main display in pixels, the space of Capture and of every
// coordinate below.
func (*Screen) Size() (int, int) {
	d, err := currentDisplay()
	if err != nil {
		return 0, 0
	}
	return d.pw, d.ph
}

func (*Screen) Capture(timeout time.Duration) (*image.RGBA, error) { return capture(timeout) }

func post(event uintptr) error {
	if event == 0 {
		return errors.New("macOS did not make the input event")
	}
	cgEventSetIntegerValueField(event, fieldUserData, EventMarker)
	lastInput.Store(time.Now().UnixNano())
	cgEventPost(hidEventTap, event)
	cfRelease(event)
	return nil
}

// ready checks the session and Accessibility, and returns the display.
func ready() (display, error) {
	if err := usable(); err != nil {
		return display{}, err
	}
	if !cgPreflightPostEventAccess() {
		return display{}, PermissionError(Accessibility)
	}
	return currentDisplay()
}

func checkPoint(d display, x, y int) error {
	if x < 0 || y < 0 || x >= d.pw || y >= d.ph {
		return fmt.Errorf("point (%d,%d) is outside the %dx%d screen", x, y, d.pw, d.ph)
	}
	return nil
}

// Mouse event types and buttons for an rfb button mask.
type mouseKinds struct{ down, up, dragged, button uint32 }

func kinds(button byte) mouseKinds {
	switch button {
	case rfb.ButtonRight:
		return mouseKinds{3, 4, 7, 1}
	case rfb.ButtonMiddle:
		return mouseKinds{25, 26, 27, 2}
	}
	return mouseKinds{1, 2, 6, 0}
}

const eventMouseMoved = 5

func (s *Screen) mouse(d display, kind uint32, x, y int, button uint32, clicks int) error {
	e := cgEventCreateMouseEvent(0, kind, d.point(x, y), button)
	if e != 0 {
		if clicks > 0 {
			cgEventSetIntegerValueField(e, fieldClickState, int64(clicks))
		}
		cgEventSetFlags(e, s.flags)
	}
	return post(e)
}

func (s *Screen) Glide(fx, fy, tx, ty int, progress func(int, int)) error {
	d, err := ready()
	if err != nil {
		return err
	}
	if err = checkPoint(d, fx, fy); err != nil {
		return err
	}
	if err = checkPoint(d, tx, ty); err != nil {
		return err
	}
	send := func(x, y int) error { return s.mouse(d, eventMouseMoved, x, y, 0, 0) }
	frames := rfb.GlideFrames(fx, fy, tx, ty)
	if frames == 0 {
		if err = send(tx, ty); err == nil && progress != nil {
			progress(tx, ty)
		}
		return err
	}
	return rfb.EasePath(fx, fy, tx, ty, frames, time.Second*time.Duration(frames)/60, send, progress)
}

// hold presses modifier keysyms and returns their release.
func (s *Screen) hold(modifiers []uint32) (func() error, error) {
	var held []macKey
	release := func() error {
		var err error
		for i := len(held) - 1; i >= 0; i-- {
			err = errors.Join(err, s.key(held[i], false))
		}
		return err
	}
	for _, m := range modifiers {
		k, err := keyFor(m)
		if err != nil {
			return nil, errors.Join(err, release())
		}
		if err = s.key(k, true); err != nil {
			return nil, errors.Join(err, release())
		}
		held = append(held, k)
	}
	return release, nil
}

func (s *Screen) Click(x, y int, button byte, count int, modifiers []uint32) error {
	if count < 1 || count > 3 {
		return errors.New("click count must be 1 to 3")
	}
	d, err := ready()
	if err != nil {
		return err
	}
	if err = checkPoint(d, x, y); err != nil {
		return err
	}
	release, err := s.hold(modifiers)
	if err != nil {
		return err
	}
	k := kinds(button)
	err = s.mouse(d, eventMouseMoved, x, y, 0, 0)
	time.Sleep(30 * time.Millisecond)
	// macOS reads a double click from the click state, not the timing.
	for i := 1; i <= count && err == nil; i++ {
		if i > 1 {
			time.Sleep(40 * time.Millisecond)
		}
		if err = s.mouse(d, k.down, x, y, k.button, i); err == nil {
			err = s.mouse(d, k.up, x, y, k.button, i)
		}
	}
	return errors.Join(err, release())
}

func (s *Screen) Scroll(x, y int, direction string, amount int) error {
	var w1, w2 int32
	switch direction {
	case "up":
		w1 = linesPerNotch
	case "down":
		w1 = -linesPerNotch
	case "left":
		w2 = linesPerNotch
	case "right":
		w2 = -linesPerNotch
	default:
		return fmt.Errorf("unknown scroll direction %q", direction)
	}
	if amount < 1 || amount > 50 {
		return errors.New("scroll amount must be 1 to 50")
	}
	d, err := ready()
	if err != nil {
		return err
	}
	if err = checkPoint(d, x, y); err != nil {
		return err
	}
	if err = s.mouse(d, eventMouseMoved, x, y, 0, 0); err != nil {
		return err
	}
	for i := 0; i < amount; i++ {
		e := cgEventCreateScrollWheelEvent2(0, scrollLine, 2, w1, w2, 0)
		if e != 0 {
			cgEventSetFlags(e, s.flags)
		}
		if err = post(e); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func (s *Screen) DragWithProgress(fx, fy, tx, ty int, button byte, steps int, duration time.Duration, progress func(int, int)) error {
	d, err := ready()
	if err != nil {
		return err
	}
	if err = checkPoint(d, fx, fy); err != nil {
		return err
	}
	if err = checkPoint(d, tx, ty); err != nil {
		return err
	}
	steps = min(max(steps, 1), 200)
	k := kinds(button)
	if err = s.mouse(d, eventMouseMoved, fx, fy, 0, 0); err != nil {
		return err
	}
	if err = s.mouse(d, k.down, fx, fy, k.button, 1); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	err = rfb.EasePath(fx, fy, tx, ty, steps, duration, func(x, y int) error { return s.mouse(d, k.dragged, x, y, k.button, 0) }, progress)
	time.Sleep(50 * time.Millisecond)
	// Always release, so a failed drag does not leave the button down.
	return errors.Join(err, s.mouse(d, k.up, tx, ty, k.button, 1))
}

// key posts one key with the modifiers held so far; a modifier updates them.
func (s *Screen) key(k macKey, down bool) error {
	if f, ok := modifierFlags[k.code]; ok {
		if down {
			s.flags |= f
		} else {
			s.flags &^= f
		}
	}
	e := cgEventCreateKeyboardEvent(0, k.code, down)
	if e != 0 {
		flags := s.flags
		if k.shift {
			flags |= flagShift
		}
		cgEventSetFlags(e, flags)
	}
	return post(e)
}

// TapKeys presses a chord in order and releases it in reverse.
func (s *Screen) TapKeys(keysyms []uint32) error {
	if _, err := ready(); err != nil {
		return err
	}
	var ks []macKey
	for _, sym := range keysyms {
		k, err := keyFor(sym)
		if err != nil {
			return err
		}
		ks = append(ks, k)
	}
	var err error
	n := 0
	for ; n < len(ks) && err == nil; n++ {
		err = s.key(ks[n], true)
	}
	for i := n - 1; i >= 0; i-- {
		err = errors.Join(err, s.key(ks[i], false))
	}
	s.flags = 0
	return err
}

// typeUnit posts one character as text, independent of the keyboard
// layout and input method (imrs typeUnits).
func (s *Screen) typeUnit(r rune, down bool) error {
	units := utf16.Encode([]rune{r})
	e := cgEventCreateKeyboardEvent(0, 0, down)
	if e != 0 {
		cgEventKeyboardSetUnicodeString(e, uintptr(len(units)), &units[0])
		cgEventSetFlags(e, 0)
	}
	return post(e)
}

// SendKeys plays keystrokes from internal/keys: Unicode keysyms as text,
// the rest as keys on a US layout.
func (s *Screen) SendKeys(events []rfb.KeyStroke, gap time.Duration) error {
	if _, err := ready(); err != nil {
		return err
	}
	defer func() { s.flags = 0 }()
	for _, e := range events {
		var err error
		if r, ok := isUnicode(e.Keysym); ok {
			err = s.typeUnit(r, e.Down)
		} else {
			var k macKey
			if k, err = keyFor(e.Keysym); err == nil {
				err = s.key(k, e.Down)
			}
		}
		if err != nil {
			return err
		}
		if !e.Down && gap > 0 {
			time.Sleep(gap)
		}
	}
	return nil
}

// The clipboard is UTF-8 text through pbcopy/pbpaste.
func clipboardCommand(name string) *exec.Cmd {
	c := exec.Command(name)
	c.Env = append(os.Environ(), "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8")
	return c
}

func (*Screen) ReadClipboard() (string, error) {
	out, err := clipboardCommand("/usr/bin/pbpaste").Output()
	return string(out), err
}

func (*Screen) SetClipboard(text string) error {
	c := clipboardCommand("/usr/bin/pbcopy")
	c.Stdin = strings.NewReader(text)
	return c.Run()
}

// Injected reports whether a CGEvent was posted by this package, so an
// overlay button can refuse a click the agent made.
func Injected(event uintptr) bool {
	return event != 0 && load() == nil && cgEventGetIntegerValueField(event, fieldUserData) == EventMarker
}

// The display methods the MCP tools use when the platform has more than one.
func (*Screen) SelectDisplay(index int) error { return SelectDisplay(index) }
func (*Screen) DisplaySummary() string        { return DisplaySummary() }
func (*Screen) DisplayNotice() string         { return DisplayNotice() }
func (*Screen) DisplayID() uint32             { return SelectedID() }
