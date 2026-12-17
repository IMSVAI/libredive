package app

import (
	"time"
	"unsafe"
)

// Only the separate × button accepts input. The badge, caption, tool
// details and chat bubbles are all click-through layered windows.
type voiceWidget struct {
	icon, caption, exit, transcript, tool *overlay
}

func newVoiceWidget(dpi int, stop func()) *voiceWidget {
	w := &voiceWidget{
		icon:       createOverlay(dpi, nil, "LibrediveListeningIcon"),
		caption:    createOverlay(dpi, nil, "LibrediveVoiceCaption"),
		transcript: createOverlay(dpi, nil, "LibredivePartial"),
		exit:       newOverlay(dpi, stop),
		tool:       createOverlay(dpi, nil, "LibrediveToolDetails"),
	}
	w.icon.iconOnly = true
	w.exit.text = "×"
	return w
}
func (w *voiceWidget) hide() {
	w.icon.pulse(false)
	for _, o := range []*overlay{w.icon, w.caption, w.exit, w.transcript, w.tool} {
		if o.hwnd != 0 {
			procShowWindow.Call(o.hwnd, 0)
		}
	}
}
func (w *voiceWidget) destroy() {
	w.hide()
	w.icon.destroy()
	w.caption.destroy()
	w.exit.destroy()
	w.transcript.destroy()
	w.tool.destroy()
}
func (w *voiceWidget) show(state voiceState) bool {
	var work winRect
	procSystemParameters.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	cx, cy := int(work.Left+work.Right)/2, int(work.Top+work.Bottom)/2
	px := func(i int) int { return int(w.icon.px(i)) }
	label, detail := state.presentation()
	w.caption.text = label
	width, height := w.caption.measure(px(270))
	x := cx - (width+px(4)+height)/2
	y := int(work.Top) + px(86)
	if !w.exit.showAt(x+width+px(4), y, height, height) || !w.caption.showAt(x, y, width, height) || !w.icon.showAt(cx-px(32), int(work.Top)+px(16), px(64), px(64)) {
		w.hide()
		return false
	}
	w.icon.pulse(state.Running)
	if o := w.transcript; o.hwnd != 0 {
		o.text = transcriptTail(state.Partial)
		if o.text == "" {
			procShowWindow.Call(o.hwnd, 0)
		} else {
			tw, th := o.measure(px(540))
			o.opacity(204)
			o.showAt(cx-tw/2, y+height+px(4), tw, th)
		}
	}
	if detail == "" || w.tool.hwnd == 0 {
		if w.tool.hwnd != 0 {
			procShowWindow.Call(w.tool.hwnd, 0)
		}
	} else {
		w.tool.text = detail
		width, height = w.tool.measure(min(px(740), int(work.Right-work.Left)-px(48)))
		height = min(height, int(work.Bottom-work.Top)/2)
		w.tool.opacity(204)
		w.tool.showAt(cx-width/2, cy-height/2, width, height)
	}
	return true
}
func (o *overlay) opacity(alpha uintptr) {
	if o.alpha != alpha {
		o.alpha = alpha
		if o.iconOnly && o.surface.dc != 0 {
			o.present()
		}
	}
}
func (o *overlay) pulse(running bool) {
	if o.hwnd == 0 {
		return
	}
	if running {
		if o.pulseStart.IsZero() {
			o.pulseStart = time.Now()
			user32.NewProc("SetTimer").Call(o.hwnd, 1, 33, 0)
		}
	} else {
		user32.NewProc("KillTimer").Call(o.hwnd, 1)
		o.pulseStart = time.Time{}
		o.opacity(220)
	}
}
