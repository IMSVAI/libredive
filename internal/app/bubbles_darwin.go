package app

import (
	"strings"
	"sync/atomic"
	"time"
)

// macBoard is the Windows bubbleBoard on AppKit: Interface replies stacked
// at the right edge while voice mode listens, fading out once the agent
// runs, with a hover × to dismiss one. Replies may arrive from any
// goroutine; panels and stacks belong to the main thread.
type macBoard struct {
	v         *macView
	chatID    atomic.Pointer[string]
	enabled   atomic.Bool
	running   bool
	dismissed map[string]bool
	stack     []*macBubble
	pool      []*panel
	timer     *time.Timer
	hover     macHover
}

type macBubble struct {
	raw, plain, replyID string
	p                   *panel
	expires             time.Time
	bounds              nsRect
	fitW, fitH          float64
	fitSize             nsSize
}

type macHover struct {
	button     *panel
	target     *macBubble
	ticker     *time.Ticker
	stop       chan struct{}
	agent      nsPoint
	agentUntil time.Time
}

const (
	bubblePad   = 16
	bubbleGap   = 10
	bubbleWidth = 420
	bubbleFade  = 250 * time.Millisecond
)

func newMacBoard(v *macView) *macBoard { return &macBoard{v: v} }

func (b *macBoard) interfaceReply(chatID, id, text string, delta bool) {
	session := b.chatID.Load()
	if session == nil || chatID == "" || *session != chatID {
		return
	}
	b.v.dispatch(func() {
		if session == b.chatID.Load() {
			b.reply(id, text, delta)
		}
	})
}

func (b *macBoard) reply(id, text string, delta bool) {
	if !b.enabled.Load() || b.dismissed[id] || id == "" || text == "" {
		return
	}
	for _, m := range b.stack {
		if m.replyID == id {
			if delta {
				text = m.raw + text
			}
			m.raw, m.plain, m.fitW = text, plainReply(text), 0
			m.expires = time.Now().Add(bubbleDuration(m.plain))
			b.update()
			return
		}
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	if len(b.stack) == 3 {
		b.recycle(b.stack[0])
		b.stack = b.stack[1:]
	}
	var p *panel
	if n := len(b.pool); n > 0 {
		p, b.pool = b.pool[n-1], b.pool[:n-1]
	} else {
		p = newPanel(true)
	}
	plain := plainReply(text)
	b.stack = append(b.stack, &macBubble{raw: text, plain: plain, replyID: id, p: p, expires: time.Now().Add(bubbleDuration(plain))})
	b.update()
}

func (b *macBoard) recycle(m *macBubble) {
	if b.hover.target == m {
		b.hover.hide()
	}
	m.p.hide()
	m.p.setText("")
	b.pool = append(b.pool, m.p)
}

func (b *macBoard) clear() {
	b.watch(false)
	b.dismissed = nil
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	for _, m := range b.stack {
		b.recycle(m)
	}
	b.stack = nil
}

func (b *macBoard) voice(s voiceState) {
	if current := b.chatID.Load(); s.Status == "listening" && (current == nil || *current != s.ChatID) {
		b.clear()
		id := s.ChatID
		b.chatID.Store(&id)
	}
	b.state(s.Status == "listening", s.Running)
}

func (b *macBoard) state(listening, running bool) {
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

func (b *macBoard) close() {
	b.chatID.Store(nil)
	b.enabled.Store(false)
	b.clear()
	for _, p := range b.pool {
		p.destroy()
	}
	b.pool = nil
	if b.hover.button != nil {
		b.hover.button.destroy()
		b.hover.button = nil
	}
}

// update fades and expires bubbles while the agent runs, then lays out
// what is left; it schedules itself for the next change.
func (b *macBoard) update() {
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	now := time.Now()
	var next time.Duration
	kept := b.stack[:0]
	for _, m := range b.stack {
		alpha := 1.0
		if b.running {
			remaining := m.expires.Sub(now)
			if remaining <= 0 {
				b.recycle(m)
				continue
			}
			wait := remaining - bubbleFade
			if wait <= 0 {
				alpha = float64(remaining) / float64(bubbleFade)
				wait = 32 * time.Millisecond
			}
			if next == 0 || wait < next {
				next = wait
			}
		}
		m.p.opacity(alpha)
		kept = append(kept, m)
	}
	b.stack = kept
	b.layout(workArea())
	b.watch(len(kept) > 0)
	if next > 0 {
		b.timer = time.AfterFunc(next, func() { b.v.dispatch(b.update) })
	}
}

// fit sizes a bubble within width×height points, ellipsizing what does
// not fit. The raw stream stays whole so a later layout can show more.
func (m *macBubble) fit(width, height float64) nsSize {
	if m.fitW == width && m.fitH == height {
		return m.fitSize
	}
	m.fitW, m.fitH = width, height
	text := ellipsize(m.plain, func(s string) bool {
		m.p.setText(s)
		w, h := m.p.measure(width)
		return w <= width && h <= height
	})
	m.p.setText(text)
	w, h := m.p.measure(width)
	m.fitSize = nsSize{w, min(h, height)}
	return m.fitSize
}

// layout stacks bubbles at the right centre of the work area, the newest
// on top, as on Windows.
func (b *macBoard) layout(work nsRect) {
	n := len(b.stack)
	if n == 0 {
		return
	}
	width, height := work.Size.W, work.Size.H
	maxW := min(bubbleWidth, width/3-2*bubblePad)
	limit := min(height*2/5, (height-2*bubblePad-bubbleGap*float64(n-1))/float64(n))
	sizes := make([]nsSize, n)
	total := -float64(bubbleGap)
	for i, m := range b.stack {
		if m.plain == "" {
			m.p.hide()
			m.bounds = nsRect{}
			continue
		}
		sizes[i] = m.fit(maxW, limit)
		total += sizes[i].H + bubbleGap
	}
	y := (height - total) / 2 // from the top
	for i := n - 1; i >= 0; i-- {
		s, m := sizes[i], b.stack[i]
		if s.W == 0 {
			continue
		}
		r := nsRect{nsPoint{work.Origin.X + width - bubblePad - s.W, work.Origin.Y + height - y - s.H}, s}
		if !m.p.showAt(r) {
			r = nsRect{}
		}
		if b.hover.target == m && m.bounds != r {
			b.hover.hide()
		}
		m.bounds = r
		y += s.H + bubbleGap
	}
}

// watch polls the pointer while bubbles show: the bubbles pass clicks
// through, and a small × appears over the one under the pointer.
func (b *macBoard) watch(active bool) {
	h := &b.hover
	if active == (h.ticker != nil) {
		return
	}
	if !active {
		h.hide()
		h.ticker.Stop()
		close(h.stop)
		h.ticker, h.stop = nil, nil
		return
	}
	if h.button == nil {
		h.button = newPanel(true)
		h.button.centered = true
		h.button.setText("×")
		h.button.addButton(h.button.box, nsRect{}, func() { b.dismiss(b.hover.target) })
	}
	h.ticker, h.stop = time.NewTicker(60*time.Millisecond), make(chan struct{})
	go func(t *time.Ticker, stop chan struct{}) {
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				b.v.dispatch(b.poll)
			}
		}
	}(h.ticker, h.stop)
}

func (h *macHover) hide() {
	if h.target != nil {
		h.button.hide()
		h.target = nil
	}
}

func near(r nsRect, p nsPoint, pad float64) bool {
	return r.Size.W > 0 && r.Size.H > 0 && p.X >= r.Origin.X-pad && p.X < r.Origin.X+r.Size.W+pad && p.Y >= r.Origin.Y-pad && p.Y < r.Origin.Y+r.Size.H+pad
}

func (b *macBoard) poll() {
	h := &b.hover
	if h.ticker == nil {
		return
	}
	p := mouseLocation()
	// The agent's own pointer is not the person hovering.
	if time.Now().Before(h.agentUntil) && max(p.X-h.agent.X, h.agent.X-p.X, p.Y-h.agent.Y, h.agent.Y-p.Y) < 1 {
		h.hide()
		return
	}
	const pad = 14
	if h.target != nil && near(h.target.bounds, p, pad) {
		return
	}
	h.hide()
	var nearest *macBubble
	best := 0.0
	for _, m := range b.stack {
		r := m.bounds
		if !near(r, p, pad) {
			continue
		}
		dx := max(0, r.Origin.X-p.X, p.X-r.Origin.X-r.Size.W)
		dy := max(0, r.Origin.Y-p.Y, p.Y-r.Origin.Y-r.Size.H)
		if d := dx*dx + dy*dy; nearest == nil || d < best {
			nearest, best = m, d
		}
	}
	if nearest == nil {
		return
	}
	const size = 22
	r := nearest.bounds
	// Top-right corner: AppKit's y grows upward.
	if h.button.showAt(nsRect{nsPoint{r.Origin.X + r.Size.W - size/2, r.Origin.Y + r.Size.H - size/2}, nsSize{size, size}}) {
		h.target = nearest
	}
}

func (b *macBoard) dismiss(target *macBubble) {
	if target == nil {
		return
	}
	for i, m := range b.stack {
		if m != target {
			continue
		}
		if m.replyID != "" {
			if b.dismissed == nil {
				b.dismissed = map[string]bool{}
			}
			b.dismissed[m.replyID] = true
		}
		b.recycle(m)
		b.stack = append(b.stack[:i], b.stack[i+1:]...)
		b.update()
		return
	}
}
