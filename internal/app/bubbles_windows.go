package app

import (
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Interface replies may arrive from any goroutine.
// All window handles and stack changes belong to the WebView thread.
type bubbleBoard struct {
	chatID    atomic.Pointer[string]
	hover     bubbleHover
	dismissed map[string]bool
	view      *appView
	dpi       int
	enabled   atomic.Bool
	running   bool
	stacks    map[string][]*bubble
	created   int
	pool      []*overlay
	timer     *time.Timer
}
type bubble struct {
	fitWidth, fitHeight int
	raw, plain          string
	bounds              winRect
	replyID             string
	window              *overlay
	expires             time.Time
}

func bubbleDuration(text string) time.Duration {
	return min(20*time.Second, 5*time.Second+time.Duration(utf8.RuneCountInString(text))*100*time.Millisecond)
}
func (b *bubbleBoard) reply(id, text string, delta bool) {
	if !b.enabled.Load() || b.dismissed[id] || id == "" || text == "" {
		return
	}
	const anchor = "right-center"
	for _, m := range b.stacks[anchor] {
		if m.replyID == id {
			if delta {
				text = m.raw + text
			}
			m.raw = text
			m.plain = plainReply(text)
			m.window.text = m.plain
			m.fitWidth = 0
			m.expires = time.Now().Add(bubbleDuration(m.window.text))
			b.update()
			return
		}
	}
	if strings.TrimSpace(text) != "" {
		b.put(text, anchor, id)
	}
}
func (b *bubbleBoard) put(text, anchor, id string) {
	stack := b.stacks[anchor]
	if len(stack) == 3 {
		b.recycle(stack[0])
		stack = stack[1:]
	}
	var o *overlay
	if n := len(b.pool); n > 0 {
		o = b.pool[n-1]
		b.pool = b.pool[:n-1]
	} else {
		o = createOverlay(b.dpi, nil, "LibrediveBubble"+string(rune('A'+b.created)))
		b.created++
		if o.hwnd == 0 {
			return
		}
	}
	o.text = plainReply(text)
	b.stacks[anchor] = append(stack, &bubble{raw: text, plain: o.text, replyID: id, window: o, expires: time.Now().Add(bubbleDuration(o.text))})
	b.update()
}
func (b *bubbleBoard) recycle(m *bubble) {
	if b.hover.target == m {
		b.hover.hide()
	}
	procShowWindow.Call(m.window.hwnd, 0)
	m.window.text = ""
	b.pool = append(b.pool, m.window)
}
func (b *bubbleBoard) clear() {
	b.watchBubbles(false)
	b.dismissed = nil
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	for key, stack := range b.stacks {
		for _, m := range stack {
			b.recycle(m)
		}
		delete(b.stacks, key)
	}
}
func (b *bubbleBoard) interfaceReply(chatID, id, text string, delta bool) {
	session := b.chatID.Load()
	if session == nil || chatID == "" || *session != chatID {
		return
	}
	b.view.Dispatch(func() {
		if session == b.chatID.Load() {
			b.reply(id, text, delta)
		}
	})
}

func (b *bubbleBoard) voice(s voiceState) {
	if current := b.chatID.Load(); s.Status == "listening" && (current == nil || *current != s.ChatID) {
		b.clear()
		id := s.ChatID
		b.chatID.Store(&id)
	}
	b.state(s.Status == "listening", s.Running)
}

func (b *bubbleBoard) state(listening, running bool) {
	if !listening {
		b.chatID.Store(nil)
	}
	b.enabled.Store(listening)
	if !listening || running && !b.running {
		b.clear()
	}
	b.running = running
	if listening && !running {
		b.update()
	}
}
func (b *bubbleBoard) close() {
	b.chatID.Store(nil)
	b.enabled.Store(false)
	b.clear()
	for _, o := range b.pool {
		o.destroy()
	}
	b.pool = nil
	if b.hover.button != nil {
		b.hover.button.destroy()
		b.hover.button = nil
	}
}
func (b *bubbleBoard) update() {
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	var work winRect
	procSystemParameters.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	now := time.Now()
	const fade = 250 * time.Millisecond
	var next time.Duration
	active := false
	for anchor, stack := range b.stacks {
		kept := stack[:0]
		for _, m := range stack {
			alpha := uintptr(255)
			if b.running {
				remaining := m.expires.Sub(now)
				if remaining <= 0 {
					b.recycle(m)
					continue
				}
				wait := remaining - fade
				if wait <= 0 {
					alpha = uintptr(255 * remaining / fade)
					wait = 32 * time.Millisecond
				}
				if next == 0 || wait < next {
					next = wait
				}
			}
			m.window.opacity(alpha)
			kept = append(kept, m)
		}
		b.stacks[anchor] = kept
		if b.view.hwnd != 0 {
			b.layout(anchor, kept, work)
			active = active || len(kept) > 0
		}
	}
	b.watchBubbles(active)
	if next > 0 {
		b.timer = time.AfterFunc(next, func() { b.view.Dispatch(b.update) })
	}
}
func (b *bubbleBoard) layout(anchor string, stack []*bubble, work winRect) {
	pad := 16 * b.dpi / 96
	gap := 10 * b.dpi / 96
	width := int(work.Right - work.Left)
	y := pad
	if anchor == "top-center" {
		y += 168 * b.dpi / 96
	}
	middle := anchor == "left-center" || anchor == "right-center" || anchor == "center"
	sizes := make([][2]int, len(stack))
	total := -gap
	height := int(work.Bottom - work.Top)
	limit := min(height*2/5, (height-2*pad-gap*(len(stack)-1))/max(1, len(stack)))
	for i, m := range stack {
		if m.plain == "" {
			procShowWindow.Call(m.window.hwnd, 0)
			m.bounds = winRect{}
			if b.hover.target == m {
				b.hover.hide()
			}
			continue
		}
		w, h := m.fit(min(420*b.dpi/96, width/3-2*pad), limit)
		sizes[i] = [2]int{w, h}
		total += h + gap
	}
	if middle {
		y = (int(work.Bottom-work.Top) - total) / 2
	}
	for i := len(stack) - 1; i >= 0; i-- {
		w, h := sizes[i][0], sizes[i][1]
		if w == 0 {
			continue
		}
		x := pad
		switch anchor {
		case "center", "top-center", "bottom-center":
			x = (width - w) / 2
		case "right-center", "top-right", "bottom-right":
			x = width - pad - w
		}
		top := int(work.Top) + y
		if strings.HasPrefix(anchor, "bottom") {
			top = int(work.Bottom) - y - h
		}
		m := stack[i]
		left := int(work.Left) + x
		r := winRect{Left: int32(left), Top: int32(top), Right: int32(left + w), Bottom: int32(top + h)}
		if !m.window.showAt(left, top, w, h) {
			r = winRect{}
		}
		if b.hover.target == m && m.bounds != r {
			b.hover.hide()
		}
		m.bounds = r
		y += h + gap
	}
}
func (o *overlay) measure(width int) (int, int) {
	dc, _, _ := user32.NewProc("GetDC").Call(o.hwnd)
	defer user32.NewProc("ReleaseDC").Call(o.hwnd, dc)
	r := winRect{Right: int32(max(width-int(o.px(28)), 1))}
	o.drawText(dc, &r, 0x400) // DT_CALCRECT
	return min(width, int(r.Right)+int(o.px(28))), int(r.Bottom) + int(o.px(22))
}
func (o *overlay) drawText(dc uintptr, r *winRect, flags uintptr) {
	o.drawTextSize(dc, r, flags, 20)
}
func (o *overlay) drawTextSize(dc uintptr, r *winRect, flags uintptr, size int) {
	face, _ := windows.UTF16PtrFromString("Segoe UI")
	g := overlayGDI.NewProc
	font, _, _ := g("CreateFontW").Call(o.px(size), 0, 0, 0, 500, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(face)))
	old, _, _ := g("SelectObject").Call(dc, font)
	defer func() { g("SelectObject").Call(dc, old); g("DeleteObject").Call(font) }()
	g("SetBkMode").Call(dc, 1)
	g("SetTextColor").Call(dc, 0xffffff)
	chars, _ := windows.UTF16FromString(o.text)
	if flags&0x20 == 0 {
		flags |= 0x10
	} // DT_WORDBREAK unless DT_SINGLELINE
	// DT_NOPREFIX keeps ampersands literal. DT_WORDBREAK wraps Korean and English.
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)-1), uintptr(unsafe.Pointer(r)), flags|0x800)
}
