// Package overlay relays MCP events to the GUI over a per-run user-only pipe.
package overlay

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type Event struct {
	X, Y, Width, Height    int
	Action, Text, Position string
}

const prefix = `\\.\pipe\libredive-overlay-`

func (e Event) Valid() bool {
	switch e.Action {
	case "show_message":
		switch e.Position {
		case "top-left", "top-center", "top-right", "left-center", "center", "right-center", "bottom-left", "bottom-center", "bottom-right":
		default:
			return false
		}
		return strings.TrimSpace(e.Text) != "" && !strings.ContainsRune(e.Text, 0) && utf8.RuneCountInString(e.Text) <= 160
	case "click", "move", "scroll", "drag":
		return e.X >= 0 && e.X < e.Width && e.Y >= 0 && e.Y < e.Height && e.Width <= 65535 && e.Height <= 65535
	}
	return false
}
func Notify(dir string, e Event) bool {
	if !e.Valid() {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "overlay.pipe"))
	if err != nil {
		return false
	}
	id := string(raw)
	if len(id) != 26 || strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	c, err := winio.DialPipeContext(ctx, prefix+id)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(500 * time.Millisecond))
	if json.NewEncoder(c).Encode(e) != nil {
		return false
	}
	var accepted bool
	return json.NewDecoder(io.LimitReader(c, 16)).Decode(&accepted) == nil && accepted
}
func Listen(dir string, fn func(Event) bool) (func(), error) {
	id := rand.Text()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	l, err := winio.ListenPipe(prefix+id, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")"})
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "overlay.pipe")
	if err = os.WriteFile(file, []byte(id), 0600); err != nil {
		l.Close()
		return nil, err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.SetDeadline(time.Now().Add(500 * time.Millisecond))
			var e Event
			ok := json.NewDecoder(io.LimitReader(c, 2048)).Decode(&e) == nil && e.Valid() && fn(e)
			_ = json.NewEncoder(c).Encode(ok)
			c.Close()
		}
	}()
	return func() {
		l.Close()
		if data, _ := os.ReadFile(file); string(data) == id {
			os.Remove(file)
		}
	}, nil
}

// Pointer returns the initial physical cursor location in framebuffer pixels.
func Pointer(w, h int) (int, int, bool) {
	var pt struct{ X, Y int32 }
	ok, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetPhysicalCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	ox, oy := (Event{Width: w, Height: h}).Physical()
	x, y := int(pt.X)-ox, int(pt.Y)-oy
	return x, y, ok != 0 && x >= 0 && y >= 0 && x < w && y < h
}

// RFB begins at (0,0). A primary-only capture has no virtual offset.
func (e Event) Physical() (int, int) {
	metrics := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")
	get := func(k uintptr) int { v, _, _ := metrics.Call(k); return int(int32(v)) }
	if e.Width == get(78) && e.Height == get(79) {
		return e.X + get(76), e.Y + get(77)
	}
	return e.X, e.Y
}
