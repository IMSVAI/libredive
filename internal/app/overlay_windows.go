package app

import (
	"encoding/json"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var overlayGDI = windows.NewLazySystemDLL("gdi32.dll")

type overlay struct {
	bubblePoll   func()
	card         *approvalCard
	surface      layerSurface
	alpha        uintptr
	hwnd, module uintptr
	class        *uint16
	text         string
	dpi          int
	stop         func()
	iconOnly     bool
	pulseStart   time.Time
}

func (o *overlay) px(n int) uintptr { return uintptr(n * o.dpi / 96) }

func newOverlay(dpi int, stop func()) *overlay {
	return createOverlay(dpi, stop, "LibrediveAgentCursor")
}
func createOverlay(dpi int, stop func(), name string) *overlay {
	o := &overlay{dpi: dpi, stop: stop}
	var module windows.Handle
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module) != nil {
		return o
	}
	o.module = uintptr(module)

	// WS_EX_NOACTIVATE | LAYERED | TOOLWINDOW | TOPMOST
	style := uintptr(0x08080088)
	o.alpha = 255
	if stop == nil {
		style |= 0x20 /* WS_EX_TRANSPARENT */
	} else {
		if name == "LibrediveAgentCursor" {
			name = "LibrediveVoice"
		}
		o.alpha = 226
	}
	label, _ := windows.UTF16PtrFromString(name)
	wc := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Procedure: windows.NewCallback(o.proc), Instance: o.module, Name: label}
	wc.Cursor, _, _ = user32.NewProc("LoadCursorW").Call(0, 32512)
	if ok, _, _ := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc))); ok == 0 {
		return o
	}
	o.class = label
	o.hwnd, _, _ = procCreateWindow.Call(style, uintptr(unsafe.Pointer(label)), 0, 0x80000000, 0, 0, 0, 0, 0, 0, o.module, 0)
	if o.hwnd != 0 {
		// WDA_EXCLUDEFROMCAPTURE, best effort for capture engines honoring DWM.
		user32.NewProc("SetWindowDisplayAffinity").Call(o.hwnd, 0x11)
	}
	return o
}

func (o *overlay) destroy() {
	o.surface.close()
	if o.hwnd != 0 {
		procDestroyWindow.Call(o.hwnd)
		o.hwnd = 0
	}
	if o.class != nil {
		user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(o.class)), o.module)
		o.class = nil
	}
}

func (o *overlay) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x113: // WM_TIMER
		if o.bubblePoll != nil {
			o.bubblePoll()
			return 0
		}
		if o.iconOnly && !o.pulseStart.IsZero() {
			o.opacity(pulseAlpha(time.Since(o.pulseStart)))
		}
		return 0
	case 0x84: // WM_NCHITTEST
		if o.stop == nil {
			return ^uintptr(0)
		}
	case 0x312:
		if c := o.card; c != nil {
			if c.tab && wp == c.serial {
				c.choose(true)
			} else if c.esc && wp == c.serial+1 {
				c.choose(false)
			}
		}
		return 0
	case 0x201:
		if o.card != nil {
			o.card.click(int(int16(lp)), int(int16(lp>>16)))
			return 0
		}
		if o.stop != nil {
			o.stop()
		}
		return 0
	case 0x10:
		if o.stop != nil {
			o.stop()
		}
		return 0
	}
	r, _, _ := procDefWindow.Call(hwnd, msg, wp, lp)
	return r
}

func (v *appView) overlays(dpi int, start string, b Backend) func() {
	_, token, _ := strings.Cut(start, "#")
	board := &bubbleBoard{dpi: dpi, view: v, stacks: make(map[string][]*bubble)}
	cursor := newOverlay(dpi, nil)
	source, ok := b.(interface{ SetCursorHandler(func(int, int, bool)) })
	if ok && cursor.hwnd != 0 {
		source.SetCursorHandler(func(x, y int, _ bool) {
			v.Dispatch(func() {
				if cursor.hwnd != 0 {
					board.hover.agent = winPoint{int32(x), int32(y)}
					board.hover.agentUntil = time.Now().Add(300 * time.Millisecond)
					if board.hover.target != nil {
						board.pollHover()
					}
					size := int(cursor.px(32))
					hot := cursorHotspot(size)
					cursor.showAt(x-hot.X, y-hot.Y, size, size)
				}
			})
		})
	}

	replies, hasReplies := b.(interface {
		SetInterfaceReplyHandler(func(string, string, string, bool))
	})
	if hasReplies {
		replies.SetInterfaceReplyHandler(board.interfaceReply)
	}
	hidden := false
	restore := func() {
		if hidden {
			hidden = false
			procShowWindow.Call(v.hwnd, 5)
			procSetForegroundWin.Call(v.hwnd)
		}
	}
	approval := v.bindApproval(dpi, token, board)
	var voice *voiceWidget
	voice = newVoiceWidget(dpi, func() {
		v.Dispatch(func() {
			approval.hide()
			board.state(false, false)
			v.chromium.Eval("window.dispatchEvent(new Event('voice-stop'))")
			voice.hide()
			restore()
		})
	})
	v.bindings["voiceReply"] = func(value string) {
		key, data, found := strings.Cut(value, "|")
		var r struct {
			ID, Text string
			Delta    bool
		}
		if !found || key != token || token == "" || json.Unmarshal([]byte(data), &r) != nil {
			return
		}
		v.Dispatch(func() { board.reply(r.ID, r.Text, r.Delta) })
	}
	v.bindings["voice"] = func(value string) {
		key, data, found := strings.Cut(value, "|")
		var state voiceState
		if !found || key != token || token == "" || json.Unmarshal([]byte(data), &state) != nil {
			return
		}
		v.Dispatch(func() {
			if (state.Status != "listening" && state.Status != "preparing") || !voice.show(state) {
				approval.hide()
				board.state(false, false)
				voice.hide()
				restore()
				return
			}
			board.voice(state)
			if !hidden {
				hidden = true
				procShowWindow.Call(v.hwnd, 0)
			}
		})
	}
	return func() {
		if ok {
			source.SetCursorHandler(nil)
		}
		if hasReplies {
			replies.SetInterfaceReplyHandler(nil)
		}
		approval.destroy()
		board.close()
		cursor.destroy()
		voice.destroy()
	}
}
