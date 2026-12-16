package desktop

import (
	"github.com/IMSVAI/libredive/internal/overlay"
	"log"
	"sync"
)

type callbacks struct {
	mu     sync.Mutex
	cursor func(int, int, bool)
	reply  func(string, string, string, bool)
	stop   func()
}

func (b *Backend) SetCursorHandler(fn func(int, int, bool)) {
	o := &b.overlay
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cursor = fn
	b.updateOverlay()
}
func (b *Backend) SetInterfaceReplyHandler(fn func(string, string, string, bool)) {
	b.overlay.mu.Lock()
	defer b.overlay.mu.Unlock()
	b.overlay.reply = fn
}
func (b *Backend) interfaceReply(chat, id, text string, delta bool) {
	b.overlay.mu.Lock()
	fn := b.overlay.reply
	b.overlay.mu.Unlock()
	if fn != nil {
		fn(chat, id, text, delta)
	}
}
func (b *Backend) updateOverlay() {
	o := &b.overlay
	if o.cursor == nil {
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
		cursor := o.cursor
		o.mu.Unlock()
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
