package app

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestBubbleHoverDismiss(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	b := &bubbleBoard{view: &appView{}, dpi: 96, stacks: make(map[string][]*bubble)}
	defer b.close()
	b.state(true, false)
	b.reply("report", "Your report is ready.", false)
	b.reply("stream", "I saved the changes.", true)
	stack := b.stacks["right-center"]
	b.layout("right-center", stack, winRect{Left: -5000, Right: -3800, Top: -3000, Bottom: -2200})
	b.watchBubbles(true)
	if !b.hover.watching {
		t.Fatal("hover timer not active")
	}
	m := stack[1]
	p := winPoint{m.bounds.Left - 8, m.bounds.Top + 15}
	b.hover.agent = p
	b.hover.agentUntil = time.Now().Add(time.Second)
	b.hoverAt(p)
	if b.hover.target != nil {
		t.Fatal("agent movement revealed close button")
	}
	b.hover.agentUntil = time.Time{}
	b.hoverAt(p)
	if b.hover.target != m {
		t.Fatal("did not find nearby message")
	}
	x := b.hover.button
	for _, o := range []*overlay{x, m.window} {
		style, _, _ := user32.NewProc("GetWindowLongW").Call(o.hwnd, ^uintptr(19))
		if (style&32 != 0) != (o != x) || style&0x08000000 == 0 {
			t.Fatal("bad hit target or focus style")
		}
		var affinity uint32
		ok, _, _ := user32.NewProc("GetWindowDisplayAffinity").Call(o.hwnd, uintptr(unsafe.Pointer(&affinity)))
		if ok != 0 && affinity != 0x11 {
			t.Fatalf("capture affinity %#x", affinity)
		}
	}
	b.hoverAt(winPoint{m.bounds.Right + 7, m.bounds.Top - 7})
	if b.hover.target != m {
		t.Fatal("lost hover over X")
	}
	x.proc(x.hwnd, 0x201, 0, 0)
	if len(b.stacks["right-center"]) != 2 {
		t.Fatal("non-device click dismissed bubble")
	}
	b.hoverAt(winPoint{})
	if b.hover.target != nil {
		t.Fatal("button remained after pointer left")
	}
	b.hoverAt(p)
	b.dismiss(b.hover.target)
	b.reply("stream", " more", true)
	if len(b.stacks["right-center"]) != 1 || b.stacks["right-center"][0].window.text != "Your report is ready." || b.hover.target != nil {
		t.Fatal("dismissed wrong message or restored stream")
	}
	b.dismiss(m)
	b.put("Reused window", "top-left", "reused")
	b.dismiss(m)
	if len(b.stacks["top-left"]) != 1 {
		t.Fatal("stale close dismissed a new message")
	}
	b.state(false, false)
	if b.hover.watching || b.hover.target != nil || len(b.dismissed) != 0 {
		t.Fatal("hover outlived voice session")
	}
}
