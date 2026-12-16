package rfb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Pointer button masks.
const (
	ButtonLeft   = 1
	ButtonMiddle = 2
	ButtonRight  = 4
	wheelUp      = 8
	wheelDown    = 16
	wheelLeft    = 32
	wheelRight   = 64
)

// Common keysyms.
const (
	KeyShift   = 0xffe1
	KeyControl = 0xffe3
	KeyAlt     = 0xffe9
	KeySuper   = 0xffeb
	KeyReturn  = 0xff0d
	KeyTab     = 0xff09
	KeyHangul  = 0xff31
	KeyHanja   = 0xff34
)

// Key sends one key press or release.
func (c *Client) Key(keysym uint32, down bool) error {
	return c.write(keyEvent(nil, keysym, down))
}

func keyEvent(b []byte, keysym uint32, down bool) []byte {
	var e [8]byte
	e[0] = 4
	if down {
		e[1] = 1
	}
	binary.BigEndian.PutUint32(e[4:], keysym)
	return append(b, e[:]...)
}

func pointerEvent(b []byte, x, y int, mask byte) []byte {
	var e [6]byte
	e[0] = 5
	e[1] = mask
	binary.BigEndian.PutUint16(e[2:], uint16(x))
	binary.BigEndian.PutUint16(e[4:], uint16(y))
	return append(b, e[:]...)
}

func (c *Client) checkPoint(x, y int) error {
	w, h := c.Size()
	if x < 0 || y < 0 || x >= w || y >= h {
		return fmt.Errorf("point (%d,%d) is outside the %dx%d screen", x, y, w, h)
	}
	return nil
}

// Move moves the pointer without pressing a button.
func (c *Client) Move(x, y int) error {
	if err := c.checkPoint(x, y); err != nil {
		return err
	}
	return c.write(pointerEvent(nil, x, y, 0))
}

// Click presses and releases button count times at (x, y), holding the
// given modifier keysyms around it.
func (c *Client) Click(x, y int, button byte, count int, modifiers []uint32) error {
	if count < 1 || count > 3 {
		return errors.New("click count must be 1 to 3")
	}
	if err := c.checkPoint(x, y); err != nil {
		return err
	}
	var b []byte
	for _, m := range modifiers {
		b = keyEvent(b, m, true)
	}
	b = pointerEvent(b, x, y, 0)
	if err := c.write(b); err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		if i > 0 {
			time.Sleep(40 * time.Millisecond)
		}
		if err := c.write(pointerEvent(pointerEvent(nil, x, y, button), x, y, 0)); err != nil {
			return err
		}
	}
	b = nil
	for i := len(modifiers) - 1; i >= 0; i-- {
		b = keyEvent(b, modifiers[i], false)
	}
	if len(b) == 0 {
		return nil
	}
	return c.write(b)
}

// Scroll turns the wheel amount notches at (x, y).
func (c *Client) Scroll(x, y int, direction string, amount int) error {
	mask := map[string]byte{"up": wheelUp, "down": wheelDown, "left": wheelLeft, "right": wheelRight}[direction]
	if mask == 0 {
		return fmt.Errorf("unknown scroll direction %q", direction)
	}
	if amount < 1 || amount > 50 {
		return errors.New("scroll amount must be 1 to 50")
	}
	if err := c.checkPoint(x, y); err != nil {
		return err
	}
	var b []byte
	for i := 0; i < amount; i++ {
		b = pointerEvent(b, x, y, mask)
		b = pointerEvent(b, x, y, 0)
	}
	return c.write(b)
}

// Glide sends an eased path in framebuffer pixels. An absolute schedule
// keeps writes and overlay updates from adding to each frame interval.
func (c *Client) Glide(fx, fy, tx, ty int, progress func(int, int)) error {
	if err := c.checkPoint(fx, fy); err != nil {
		return err
	}
	if err := c.checkPoint(tx, ty); err != nil {
		return err
	}
	frames := GlideFrames(fx, fy, tx, ty)
	if frames == 0 {
		if err := c.Move(tx, ty); err != nil {
			return err
		}
		if progress != nil {
			progress(tx, ty)
		}
		return nil
	}
	return c.path(fx, fy, tx, ty, 0, frames, time.Second*time.Duration(frames)/60, progress)
}

// GlideFrames is how many 60 Hz frames a pointer glide takes: 0 when there
// is nothing to move. Shared by every platform's pointer.
func GlideFrames(fx, fy, tx, ty int) int {
	distance := math.Hypot(float64(tx-fx), float64(ty-fy))
	if distance == 0 {
		return 0
	}
	return 9 + min(9, int(math.Round(distance/160)))
}

func (c *Client) path(fx, fy, tx, ty int, mask byte, steps int, duration time.Duration, progress func(int, int)) error {
	return EasePath(fx, fy, tx, ty, steps, duration, func(x, y int) error { return c.write(pointerEvent(nil, x, y, mask)) }, progress)
}

// EasePath sends an eased path on an absolute schedule, so the time spent
// sending does not add to each frame interval.
func EasePath(fx, fy, tx, ty, steps int, duration time.Duration, send func(int, int) error, progress func(int, int)) error {
	start := time.Now()
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		t = t * t * (3 - 2*t)
		x := fx + int(math.Round(float64(tx-fx)*t))
		y := fy + int(math.Round(float64(ty-fy)*t))
		time.Sleep(time.Until(start.Add(duration * time.Duration(i) / time.Duration(steps))))
		if err := send(x, y); err != nil {
			return err
		}
		if progress != nil {
			progress(x, y)
		}
	}
	return nil
}

// Drag presses button at from, moves to to in steps over duration, and
// releases it there.
func (c *Client) Drag(fx, fy, tx, ty int, button byte, steps int, duration time.Duration) error {
	return c.DragWithProgress(fx, fy, tx, ty, button, steps, duration, nil)
}

// DragWithProgress reports each successfully written position while dragging.
func (c *Client) DragWithProgress(fx, fy, tx, ty int, button byte, steps int, duration time.Duration, progress func(int, int)) error {
	if err := c.checkPoint(fx, fy); err != nil {
		return err
	}
	if err := c.checkPoint(tx, ty); err != nil {
		return err
	}
	if steps < 1 {
		steps = 1
	}
	if steps > 200 {
		steps = 200
	}
	if err := c.write(pointerEvent(pointerEvent(nil, fx, fy, 0), fx, fy, button)); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	if err := c.path(fx, fy, tx, ty, button, steps, duration, progress); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	return c.write(pointerEvent(nil, tx, ty, 0))
}

// TapKeys presses keysyms in order and releases them in reverse: a chord
// such as ctrl+shift+esc.
func (c *Client) TapKeys(keysyms []uint32) error {
	var b []byte
	for _, k := range keysyms {
		b = keyEvent(b, k, true)
	}
	for i := len(keysyms) - 1; i >= 0; i-- {
		b = keyEvent(b, keysyms[i], false)
	}
	return c.write(b)
}

// SendKeys sends a prepared sequence of key events, pausing gap after each
// key release.
func (c *Client) SendKeys(events []KeyStroke, gap time.Duration) error {
	for _, e := range events {
		if err := c.write(keyEvent(nil, e.Keysym, e.Down)); err != nil {
			return err
		}
		if !e.Down && gap > 0 {
			time.Sleep(gap)
		}
	}
	return nil
}

// KeyStroke is one key press or release.
type KeyStroke struct {
	Keysym uint32
	Down   bool
}

// setClassic sends ClientCutText. Classic RFB clipboard text is Latin-1.
func (c *Client) setClassic(text string) error {
	var latin []byte
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		if r > 255 {
			return errors.New("classic VNC clipboard carries Latin-1 only")
		}
		latin = append(latin, byte(r))
	}
	b := make([]byte, 8, 8+len(latin))
	b[0] = 6
	binary.BigEndian.PutUint32(b[4:], uint32(len(latin)))
	return c.write(append(b, latin...))
}

// Clipboard returns the last clipboard text the server sent.
func (c *Client) Clipboard() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.clipboard, c.clipSeen
}
