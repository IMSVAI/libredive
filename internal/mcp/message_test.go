package mcp

import (
	"github.com/IMSVAI/libredive/internal/overlay"
	"sync"
	"testing"
)

func TestPointerNotifications(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LIBREDIVE_STATE", dir)
	var mu sync.Mutex
	var last overlay.Event
	stop, err := overlay.Listen(dir, func(ev overlay.Event) bool { mu.Lock(); defer mu.Unlock(); last = ev; return true })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	var d desktop
	notify, finish := d.pointer(1920, 1080)
	for x := 0; x < 500; x++ {
		notify(x, 0, "move")
	}
	notify(500, 2, "click")
	finish()
	mu.Lock()
	defer mu.Unlock()
	if last != d.last || last.Action != "click" || last.X != 500 || last.Y != 2 {
		t.Fatal(last, d.last)
	}
}
