package app

import (
	"encoding/json"
	"strings"
	"unsafe"
)

type approvalPrompt struct {
	Key, Title, Approve, Reject string
	Options                     []struct{ OptionID, Name string }
}
type approvalCard struct {
	window   *overlay
	prompt   approvalPrompt
	answer   func(string, string)
	serial   uintptr
	tab, esc bool
}

func newApprovalCard(dpi int, answer func(string, string)) *approvalCard {
	c := &approvalCard{answer: answer}
	c.window = createOverlay(dpi, func() { c.choose(false) }, "LibrediveApproval")
	c.window.card = c
	return c
}
func (c *approvalCard) hide() {
	if c.tab {
		user32.NewProc("UnregisterHotKey").Call(c.window.hwnd, c.serial)
	}
	if c.esc {
		user32.NewProc("UnregisterHotKey").Call(c.window.hwnd, c.serial+1)
	}
	c.tab, c.esc = false, false
	c.prompt = approvalPrompt{}
	if c.window.hwnd != 0 {
		procShowWindow.Call(c.window.hwnd, 0)
	}
}
func (c *approvalCard) destroy() { c.hide(); c.window.destroy() }
func (c *approvalCard) choose(allow bool) {
	if allow {
		if c.prompt.Approve != "" {
			c.selectOption(c.prompt.Approve)
		}
	} else {
		c.selectOption(c.prompt.Reject)
	}
}
func (c *approvalCard) selectOption(id string) {
	key := c.prompt.Key
	if key == "" {
		return
	}
	c.hide()
	c.answer(key, id)
}
func (c *approvalCard) show(p approvalPrompt) {
	if p.Key == c.prompt.Key {
		return
	}
	c.hide()
	o := c.window
	if p.Key == "" || o.hwnd == 0 {
		return
	}
	c.prompt = p
	var work winRect
	procSystemParameters.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	w := min(int(o.px(440)), int(work.Right-work.Left)-16)
	x := int(work.Left+work.Right)/2 - w/2
	y := int(work.Top) + int(o.px(184))
	o.text = "Approval required\n" + strings.Join(strings.Fields(strings.ReplaceAll(p.Title, "\x00", "")), " ")
	if !o.showAt(x, y, w, int(o.px(144+44*len(p.Options)))) {
		c.hide()
		return
	}
	// Distinct IDs prevent queued WM_HOTKEY messages answering a later card.
	c.serial = c.serial%0xbffc + 2
	reg := func(id, key uintptr) bool {
		ok, _, _ := user32.NewProc("RegisterHotKey").Call(o.hwnd, id, 0x4000, key)
		return ok != 0
	}
	c.tab = p.Approve != "" && reg(c.serial, 9)
	c.esc = reg(c.serial+1, 27)
	o.surface.close()
	if !o.showAt(x, y, w, int(o.px(144+44*len(p.Options)))) {
		c.hide()
	}
}
func (c *approvalCard) click(x, y int) {
	o := c.window
	pad := int(o.px(14))
	if x < pad || x >= o.surface.width-pad {
		return
	}
	for i, opt := range c.prompt.Options {
		if y >= int(o.px(106+i*44)) && y < int(o.px(146+i*44)) {
			c.selectOption(opt.OptionID)
			return
		}
	}
}
func (c *approvalCard) draw(dc uintptr, r winRect) {
	o := c.window
	r.Bottom = int32(o.px(104))
	o.drawText(dc, &r, 0x8000)
	saved := o.text
	defer func() { o.text = saved }()

	for i, opt := range c.prompt.Options {
		box := r
		box.Top = int32(o.px(106 + i*44))
		box.Bottom = int32(o.px(146 + i*44))
		brush, _, _ := overlayGDI.NewProc("CreateSolidBrush").Call(0x383838)
		user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&box)), brush)
		overlayGDI.NewProc("DeleteObject").Call(brush)
		o.text = strings.Join(strings.Fields(strings.ReplaceAll(opt.Name, "\x00", "")), " ")
		box.Top += int32(o.px(9))
		o.drawText(dc, &box, 1)
	}
	var hints []string
	if c.tab {
		hints = append(hints, "Tab 승인")
	}
	if c.esc {
		hints = append(hints, "Esc 취소")
	}
	if len(hints) > 0 {
		o.text = strings.Join(hints, " · ")
		r.Top = int32(o.px(112 + 44*len(c.prompt.Options)))
		r.Bottom = r.Top + int32(o.px(24))
		o.drawTextSize(dc, &r, 1, 14)
	}
}

func (v *appView) bindApproval(dpi int, token string, board *bubbleBoard) *approvalCard {
	c := newApprovalCard(dpi, func(key, option string) {
		data, _ := json.Marshal(map[string]any{"key": key, "optionId": option})
		v.Dispatch(func() {
			v.chromium.Eval("window.dispatchEvent(new CustomEvent('voice-answer',{detail:" + string(data) + "}))")
		})
	})
	v.bindings["voiceApproval"] = func(value string) {
		key, data, ok := strings.Cut(value, "|")
		var p approvalPrompt
		if !ok || token == "" || key != token || json.Unmarshal([]byte(data), &p) != nil {
			return
		}
		v.Dispatch(func() {
			if board.enabled.Load() {
				c.show(p)
			} else {
				c.hide()
			}
		})
	}
	return c
}
