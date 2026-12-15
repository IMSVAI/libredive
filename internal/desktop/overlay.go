package desktop

import (
	"github.com/IMSVAI/libredive/internal/overlay"
	"log"
	"sync"
)

type callbacks struct {
	mu      sync.Mutex
	cursor  func(int, int, bool)
	message func(string, string) bool
	stop    func()
}

func (b *Backend) SetCursorHandler(fn func(int, int, bool)) {
	o := &b.overlay
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cursor = fn
	b.updateOverlay()
}
func (b *Backend) SetMessageHandler(fn func(string, string) bool) {
	o := &b.overlay
	o.mu.Lock()
	defer o.mu.Unlock()
	o.message = fn
	b.updateOverlay()
}
func (b *Backend) updateOverlay() {
	o := &b.overlay
	if o.cursor == nil && o.message == nil {
		if o.stop != nil {
			o.stop()
			o.stop = nil
		}
		return
	}
	if o.stop != nil {
		return
	}
	stop, err := overlay.Listen(b.StateDir(), func(e overlay.Event) bool {
		o.mu.Lock()
		cursor, message := o.cursor, o.message
		o.mu.Unlock()
		if e.Action == "show_message" {
			return message != nil && message(e.Text, e.Position)
		}
		if cursor == nil {
			return false
		}
		x, y := e.Physical()
		cursor(x, y, e.Action == "click")
		return true
	})
	if err != nil {
		log.Printf("overlay unavailable: %v", err)
		return
	}
	o.stop = stop
}
