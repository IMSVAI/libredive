package mcp

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"time"

	"github.com/IMSVAI/libredive/internal/appdir"
	"github.com/IMSVAI/libredive/internal/keys"
	"github.com/IMSVAI/libredive/internal/overlay"
	"github.com/IMSVAI/libredive/internal/rfb"
	"golang.org/x/image/draw"
)

// screen is the self-control surface: the local VNC server on Windows
// (rfb.Client) and CoreGraphics/ScreenCaptureKit on macOS. Coordinates are
// full-resolution screen pixels; tools scale them from screenshot pixels.
type screen interface {
	Size() (int, int)
	Capture(timeout time.Duration) (*image.RGBA, error)
	Glide(fx, fy, tx, ty int, progress func(int, int)) error
	Click(x, y int, button byte, count int, modifiers []uint32) error
	Scroll(x, y int, direction string, amount int) error
	DragWithProgress(fx, fy, tx, ty int, button byte, steps int, duration time.Duration, progress func(int, int)) error
	TapKeys(keysyms []uint32) error
	SendKeys(events []rfb.KeyStroke, gap time.Duration) error
	ReadClipboard() (string, error)
	SetClipboard(text string) error
	Err() error
	Close() error
}

// displays is offered by a screen with more than one display (macOS):
// screenshot can switch displays, and replies report a lost one.
type displays interface {
	SelectDisplay(index int) error
	DisplaySummary() string
	DisplayNotice() string
	DisplayID() uint32
}

func displayOf(c screen) uint32 {
	if s, ok := c.(displays); ok {
		return s.DisplayID()
	}
	return 0
}

type desktop struct {
	dir  string
	c    screen
	last overlay.Event
}

// Keep one outstanding overlay position. A busy GUI must never delay VNC
// button release or build up a queue of obsolete animation frames.
func (d *desktop) pointer(w, h int) (func(int, int, string), func()) {
	dir := d.directory()
	display := displayOf(d.c)
	pending := make(chan overlay.Event, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range pending {
			overlay.Notify(dir, ev)
		}
	}()
	return func(x, y int, action string) {
		d.last = overlay.Event{X: x, Y: y, Width: w, Height: h, Action: action, Display: display}
		select {
		case <-pending:
		default:
		}
		pending <- d.last
	}, func() { close(pending); <-done }
}

func (d *desktop) approach(w, h, x, y int, notify func(int, int, string)) error {
	fx, fy := d.last.X, d.last.Y
	if d.last.Width != w || d.last.Height != h || d.last.Display != displayOf(d.c) {
		var ok bool
		fx, fy, ok = overlay.Pointer(w, h)
		if !ok {
			fx, fy = x, y
		}
	}
	return d.c.Glide(fx, fy, x, y, func(px, py int) { notify(px, py, "move") })
}

func (d *desktop) directory() string {
	if d.dir != "" {
		return d.dir
	}
	return stateDir()
}
func stateDir() string {
	if dir := os.Getenv("LIBREDIVE_STATE"); dir != "" {
		return dir
	}
	return appdir.Default()
}
func (d *desktop) close() {
	if d.c != nil {
		d.c.Close()
		d.c = nil
	}
}

const timeout = 10 * time.Second

func (d *desktop) connect() (*image.RGBA, error) {
	if d.c != nil && d.c.Err() == nil {
		return nil, nil
	}
	d.close()
	c, err := openScreen(d.directory())
	if err != nil {
		return nil, err
	}
	d.c = c
	img, err := c.Capture(timeout)
	if err != nil {
		d.close()
	}
	return img, err
}
func fit(w, h int) (int, int) {
	factor := min(1.0, 1280.0/float64(w), 720.0/float64(h))
	return max(1, int(math.Round(float64(w)*factor))), max(1, int(math.Round(float64(h)*factor)))
}
func screenshot(img *image.RGBA, format string) ([]object, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	sw, sh := fit(w, h)
	if sw != w || sh != h {
		dst := image.NewRGBA(image.Rect(0, 0, sw, sh))
		draw.BiLinear.Scale(dst, dst.Rect, img, img.Rect, draw.Src, nil)
		img = dst
	}
	var b bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&b, img)
	} else {
		format = "jpeg"
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 88})
	}
	if err != nil {
		return nil, err
	}
	return []object{message(fmt.Sprintf("Screen %dx%d, screenshot %dx%d, scale %.6f x %.6f. Use screenshot pixels.", w, h, sw, sh, float64(sw)/float64(w), float64(sh)/float64(h))), {"type": "image", "mimeType": "image/" + format, "data": base64.StdEncoding.EncodeToString(b.Bytes())}}, nil
}
func integer(a object, key string, fallback int) int {
	if n, ok := a[key].(float64); ok {
		return int(n)
	}
	return fallback
}
func point(a object, w, h int) (int, int, error) {
	x, y := integer(a, "x", -1), integer(a, "y", -1)
	sw, sh := fit(w, h)
	if x < 0 || y < 0 || x >= sw || y >= sh {
		return 0, 0, fmt.Errorf("point outside %dx%d screenshot", sw, sh)
	}
	return x * w / sw, y * h / sh, nil
}
func (d *desktop) call(name string, a object) ([]object, error) {
	frame, err := d.connect()
	if err != nil {
		return nil, err
	}
	c := d.c
	out, err := d.run(c, frame, name, a)
	if s, ok := c.(displays); ok && err == nil {
		// Say so when the chosen display went away and another took its place.
		if notice := s.DisplayNotice(); notice != "" {
			out = append([]object{message(notice)}, out...)
		}
	}
	return out, err
}

func (d *desktop) run(c screen, frame *image.RGBA, name string, a object) ([]object, error) {
	var err error
	if n, ok := a["display"].(float64); ok && name == "screenshot" {
		s, ok := c.(displays)
		if !ok {
			return nil, errors.New("this computer offers one display")
		}
		if err = s.SelectDisplay(int(n)); err != nil {
			return nil, err
		}
		frame = nil // the connect frame may show another display
	}
	w, h := c.Size()
	button := byte(rfb.ButtonLeft)
	switch a["button"] {
	case "right":
		button = rfb.ButtonRight
	case "middle":
		button = rfb.ButtonMiddle
	}
	switch name {
	case "screenshot":
		if frame == nil {
			frame, err = c.Capture(timeout)
			if err != nil {
				d.close()
				return nil, err
			}
		}
		format, _ := a["format"].(string)
		out, err := screenshot(frame, format)
		if s, ok := c.(displays); ok && err == nil {
			if summary := s.DisplaySummary(); summary != "" {
				out[0]["text"] = out[0]["text"].(string) + " " + summary
			}
		}
		return out, err
	case "click", "move", "scroll":
		x, y, e := point(a, w, h)
		if e != nil {
			return nil, e
		}
		var modifiers []uint32
		if name == "click" {
			mods, _ := a["modifiers"].([]any)
			for _, mod := range mods {
				k, e := keys.Chord(mod.(string))
				if e != nil {
					return nil, e
				}
				modifiers = append(modifiers, k...)
			}
		}
		notify, finish := d.pointer(w, h)
		defer finish()
		if err = d.approach(w, h, x, y, notify); err == nil && name != "move" {
			if name == "scroll" {
				err = c.Scroll(x, y, a["direction"].(string), integer(a, "amount", 3))
			} else {
				err = c.Click(x, y, button, integer(a, "count", 1), modifiers)
			}
			if err == nil {
				notify(x, y, name)
			}
		}
	case "drag":
		x, y, e := point(a["from"].(object), w, h)
		if e != nil {
			return nil, e
		}
		tx, ty, e := point(a["to"].(object), w, h)
		if e != nil {
			return nil, e
		}
		notify, finish := d.pointer(w, h)
		defer finish()
		if err = d.approach(w, h, x, y, notify); err == nil {
			duration := integer(a, "duration_ms", 400)
			steps := integer(a, "steps", max(1, (duration*60+500)/1000))
			err = c.DragWithProgress(x, y, tx, ty, button, steps, time.Duration(duration)*time.Millisecond, func(px, py int) { notify(px, py, "drag") })
		}
	case "press_key":
		k, e := keys.Chord(a["keys"].(string))
		if e != nil {
			return nil, e
		}
		err = c.TapKeys(k)
	case "type_text":
		err = typeText(c, a)
	case "clipboard_set":
		err = c.SetClipboard(a["text"].(string))
	case "clipboard_get":
		var t string
		t, err = c.ReadClipboard()
		if err == nil {
			return []object{message(t)}, nil
		}
	}
	// Never replay a partially delivered click or key sequence.
	if err != nil {
		d.close()
		return nil, err
	}
	return []object{message("OK")}, nil
}
func typeText(c screen, a object) error {
	text := a["text"].(string)
	var strokes []rfb.KeyStroke
	var err error
	delay := 5
	switch a["mode"] {
	case "clipboard":
		old, e := c.ReadClipboard()
		if e != nil {
			return fmt.Errorf("cannot preserve clipboard: %w", e)
		}
		if e = c.SetClipboard(text); e != nil {
			return e
		}
		time.Sleep(300 * time.Millisecond)
		chord, _ := keys.Chord(pasteChord)
		e = c.TapKeys(chord)
		time.Sleep(400 * time.Millisecond)
		return errors.Join(e, c.SetClipboard(old))
	case "scancode":
		delay = 20
		start := keys.IMEEnglish
		if a["ime"] == "korean" {
			start = keys.IMEKorean
		}
		toggle := uint32(rfb.KeyHangul)
		if a["toggle"] == "right_alt" {
			toggle = 0xffea
		}
		var end keys.IME
		strokes, end, err = keys.Scancode(text, start, toggle)
		if end != start {
			strokes = append(strokes, rfb.KeyStroke{Keysym: toggle, Down: true}, rfb.KeyStroke{Keysym: toggle})
		}
	default:
		strokes, err = keys.Unicode(text)
	}
	if err != nil {
		return err
	}
	gap := time.Duration(integer(a, "key_delay_ms", delay)) * time.Millisecond
	if time.Duration(len(strokes)/2)*gap > 20*time.Second {
		return errors.New("typing delay exceeds 20 seconds; split the text or use clipboard")
	}
	return c.SendKeys(strokes, gap)
}
