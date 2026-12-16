package app

import (
	"time"
	"unsafe"
)

var (
	bubbleCursorPos   = user32.NewProc("GetCursorPos")
	bubbleInputSource = user32.NewProc("GetCurrentInputMessageSource")
)

// A single small layered window accepts clicks. The larger message windows
// keep WS_EX_TRANSPARENT even when the pointer is over their text.
type bubbleHover struct {
	button     *overlay
	target     *bubble
	watching   bool
	agent      winPoint
	agentUntil time.Time
}

func (b *bubbleBoard) watchBubbles(active bool) {
	h := &b.hover
	if active == h.watching {
		return
	}
	if !active {
		h.hide()
		user32.NewProc("KillTimer").Call(h.button.hwnd, 1)
		h.watching = false
		return
	}
	if h.button == nil {
		h.button = createOverlay(b.dpi, b.closeHovered, "LibrediveBubbleClose")
		h.button.text = "×"
		h.button.bubblePoll = b.pollHover
	}
	if h.button.hwnd != 0 {
		id, _, _ := user32.NewProc("SetTimer").Call(h.button.hwnd, 1, 60, 0)
		h.watching = id != 0
	}
}

func (h *bubbleHover) hide() {
	if h.target != nil {
		procShowWindow.Call(h.button.hwnd, 0)
		h.target = nil
	}
}

func (b *bubbleBoard) pollHover() {
	if !b.hover.watching {
		return
	}
	var p winPoint
	ok, _, _ := bubbleCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if ok == 0 {
		b.hover.hide()
		return
	}
	b.hoverAt(p)
}

func nearBubble(r winRect, p winPoint, pad int32) bool {
	return r.Right > r.Left && r.Bottom > r.Top && p.X >= r.Left-pad && p.X < r.Right+pad && p.Y >= r.Top-pad && p.Y < r.Bottom+pad
}

func (b *bubbleBoard) hoverAt(p winPoint) {
	h := &b.hover
	if p == h.agent && time.Now().Before(h.agentUntil) {
		h.hide()
		return
	}
	pad := int32(14 * b.dpi / 96)
	// Keep the target stable as the pointer crosses the corner onto the X.
	if h.target != nil && nearBubble(h.target.bounds, p, pad) {
		return
	}
	h.hide()
	var nearest *bubble
	var best int64
	for _, stack := range b.stacks {
		for _, m := range stack {
			r := m.bounds
			if !nearBubble(r, p, pad) {
				continue
			}
			dx, dy := int64(max(0, r.Left-p.X, p.X-r.Right)), int64(max(0, r.Top-p.Y, p.Y-r.Bottom))
			if d := dx*dx + dy*dy; nearest == nil || d < best {
				nearest, best = m, d
			}
		}
	}
	if nearest == nil {
		return
	}
	size := int(h.button.px(22))
	r := nearest.bounds
	if h.button.showAt(int(r.Right)-size/2, int(r.Top)-size/2, size, size) {
		h.target = nearest
	}
}

// Ignore injected input from desktop automation, including VNC clicks.
// A window message sent without a device source must not dismiss a message.
func (b *bubbleBoard) closeHovered() {
	var source struct{ device, origin uint32 }
	ok, _, _ := bubbleInputSource.Call(uintptr(unsafe.Pointer(&source)))
	if ok != 0 && source.origin == 1 { // IMO_HARDWARE
		b.dismiss(b.hover.target)
	}
}

func (b *bubbleBoard) dismiss(target *bubble) {
	if target == nil {
		return
	}
	for anchor, stack := range b.stacks {
		for i, m := range stack {
			if m != target {
				continue
			}
			if m.replyID != "" {
				if b.dismissed == nil {
					b.dismissed = make(map[string]bool)
				}
				b.dismissed[m.replyID] = true
			}
			b.recycle(m)
			b.stacks[anchor] = append(stack[:i], stack[i+1:]...)
			b.update()
			return
		}
	}
}
