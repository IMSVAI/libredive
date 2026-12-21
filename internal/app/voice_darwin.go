package app

import (
	"bytes"
	"image/png"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
)

// macVoice is the voice-mode badge: the diver icon, a caption with a ×
// that stops listening, the live transcript tail and tool details, laid
// out at the top centre of the main screen as on Windows.
type macVoice struct {
	icon, caption, exit, transcript, tool *panel
	pulse                                 chan struct{}
}

func newMacVoice(stop func()) *macVoice {
	w := &macVoice{caption: newPanel(true), exit: newPanel(true), transcript: newPanel(true), tool: newPanel(true)}
	if img, err := png.Decode(bytes.NewReader(diverPNG)); err == nil {
		w.icon = imagePanel(img, 64)
	} else {
		w.icon = newPanel(false)
	}
	w.caption.centered = true
	w.exit.centered = true
	w.exit.setText("×")
	w.exit.addButton(w.exit.box, nsRect{}, stop)
	return w
}

func (w *macVoice) panels() []*panel {
	return []*panel{w.icon, w.caption, w.exit, w.transcript, w.tool}
}

func (w *macVoice) hide() {
	w.setPulse(false)
	for _, p := range w.panels() {
		p.hide()
	}
}

func (w *macVoice) destroy() {
	w.hide()
	for _, p := range w.panels() {
		p.destroy()
	}
}

func (w *macVoice) show(state voiceState) bool {
	work := workArea()
	cx := work.Origin.X + work.Size.W/2
	top := work.Origin.Y + work.Size.H
	label, detail := state.presentation()
	w.caption.setText(label)
	cw, ch := w.caption.measure(270)
	x := cx - (cw+4+ch)/2
	y := top - 86 - ch
	if !w.icon.showAt(nsRect{nsPoint{cx - 32, top - 16 - 64}, nsSize{64, 64}}) ||
		!w.caption.showAt(nsRect{nsPoint{x, y}, nsSize{cw, ch}}) ||
		!w.exit.showAt(nsRect{nsPoint{x + cw + 4, y}, nsSize{ch, ch}}) {
		w.hide()
		return false
	}
	w.setPulse(state.Running)
	if text := transcriptTail(state.Partial); text == "" {
		w.transcript.hide()
	} else {
		w.transcript.setText(text)
		tw, th := w.transcript.measure(540)
		w.transcript.opacity(0.8)
		w.transcript.showAt(nsRect{nsPoint{cx - tw/2, y - 4 - th}, nsSize{tw, th}})
	}
	if detail = strings.TrimSpace(detail); detail == "" {
		w.tool.hide()
	} else {
		w.tool.setText(detail)
		tw, th := w.tool.measure(min(740, work.Size.W-48))
		th = min(th, work.Size.H/2)
		w.tool.opacity(0.8)
		w.tool.showAt(nsRect{nsPoint{cx - tw/2, work.Origin.Y + (work.Size.H-th)/2}, nsSize{tw, th}})
	}
	return true
}

// setPulse breathes the icon while the agent runs (pulseAlpha, shared
// with Windows) and holds it steady otherwise.
func (w *macVoice) setPulse(running bool) {
	if running == (w.pulse != nil) {
		return
	}
	if !running {
		close(w.pulse)
		w.pulse = nil
		w.icon.opacity(220.0 / 255)
		return
	}
	stop := make(chan struct{})
	w.pulse = stop
	start := time.Now()
	go func() {
		t := time.NewTicker(33 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				alpha := float64(pulseAlpha(time.Since(start))) / 255
				if current != nil {
					current.dispatch(func() {
						if w.pulse == stop {
							w.icon.opacity(alpha)
						}
					})
				}
			}
		}
	}()
}

// macApproval is the voice-mode permission card: the request and one row
// per option. It is the only card that takes clicks.
type macApproval struct {
	p      *panel
	prompt approvalPrompt
	rows   []*panel
	answer func(key, option string)
	// Tab approves and Esc rejects while the card is up, as on Windows
	// (global hot keys; see hotkey_darwin.go), with a hint line.
	keys []func()
	hint objc.ID
}

func newMacApproval(answer func(string, string)) *macApproval {
	c := &macApproval{p: newPanel(true), answer: answer}
	c.hint = c.p.addLabel(c.p.box, 13)
	c.hint.Send(sel("setAlignment:"), 1) // centre
	c.hint.Send(sel("setHidden:"), true)
	return c
}

func (c *macApproval) hide() {
	for _, unregister := range c.keys {
		unregister()
	}
	c.keys = nil
	c.hint.Send(sel("setHidden:"), true)
	c.prompt = approvalPrompt{}
	c.p.clearButtons()
	for _, r := range c.rows {
		r.destroy()
	}
	c.rows = nil
	c.p.hide()
}

func (c *macApproval) destroy() { c.hide(); c.p.destroy() }

func (c *macApproval) choose(id string) {
	key := c.prompt.Key
	if key == "" {
		return
	}
	c.hide()
	c.answer(key, id)
}

func (c *macApproval) show(p approvalPrompt) {
	if p.Key == c.prompt.Key {
		return
	}
	c.hide()
	c.prompt = p
	const width, rowH, rowGap, hintH = 440.0, 36.0, 8.0, 22.0
	c.p.setText(strings.TrimSpace(p.Title))
	_, th := c.p.measure(width)
	n := float64(len(p.Options))
	// Windows' hot keys, the same meaning: Tab the approve option, Esc the
	// reject one (an empty reject cancels the request).
	var hints []string
	if p.Approve != "" {
		if off, err := registerHotKey(keyTab, func() { c.choose(c.prompt.Approve) }); err == nil {
			c.keys = append(c.keys, off)
			hints = append(hints, "Tab 승인")
		}
	}
	if off, err := registerHotKey(keyEscape, func() { c.choose(c.prompt.Reject) }); err == nil {
		c.keys = append(c.keys, off)
		hints = append(hints, "Esc 취소")
	}
	extra := 0.0
	if len(hints) > 0 {
		extra = hintH
	}
	h := th + n*(rowH+rowGap) + panelPadY + extra
	work := workArea()
	frame := nsRect{nsPoint{work.Origin.X + (work.Size.W-width)/2, work.Origin.Y + (work.Size.H-h)/2}, nsSize{width, h}}
	// Rows are their own panels above the card, so each has its own button.
	c.p.showAt(frame)
	// Keep the title at the top of the card.
	sendSetRect(c.p.label, sel("setFrame:"), nsRect{nsPoint{panelPadX, h - th + panelPadY}, nsSize{width - 2*panelPadX, th - 2*panelPadY}})
	for i, opt := range p.Options {
		row := newPanel(true)
		row.centered = true
		row.box.Send(sel("layer")).Send(sel("setBackgroundColor:"), objcCGColor(color(0.22, 1)))
		row.setText(strings.Join(strings.Fields(strings.ReplaceAll(opt.Name, "\x00", "")), " "))
		id := opt.OptionID
		row.addButton(row.box, nsRect{}, func() { c.choose(id) })
		y := frame.Origin.Y + h - th - (float64(i)+1)*(rowH+rowGap)
		row.showAt(nsRect{nsPoint{frame.Origin.X + panelPadX, y}, nsSize{width - 2*panelPadX, rowH}})
		c.rows = append(c.rows, row)
	}
	if len(hints) > 0 {
		c.hint.Send(sel("setStringValue:"), nsString(strings.Join(hints, " · ")))
		sendSetRect(c.hint, sel("setFrame:"), nsRect{nsPoint{panelPadX, panelPadY / 2}, nsSize{width - 2*panelPadX, hintH - 4}})
		c.hint.Send(sel("setHidden:"), false)
	}
}
