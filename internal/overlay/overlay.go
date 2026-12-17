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

	"github.com/IMSVAI/libredive/internal/localipc"
)

type Event struct {
	X, Y, Width, Height int
	Action              string
	// Display is the macOS CGDirectDisplayID the pixels belong to; 0 is the
	// main display. Windows always sends 0.
	Display uint32 `json:",omitempty"`
}

const prefix = `libredive-overlay-`

func (e Event) Valid() bool {
	switch e.Action {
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
	c, err := localipc.Dial(ctx, prefix+id)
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
	l, err := localipc.Listen(prefix+id, 0)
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
