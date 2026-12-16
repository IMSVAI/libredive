package app

import (
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestBubbleBoard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	board := &bubbleBoard{view: &appView{}, dpi: 96, stacks: make(map[string][]*bubble)}
	defer board.close()
	const a = "bottom-center"
	board.state(true, true)
	if bubbleDuration(strings.Repeat("문", 200)) != 20*time.Second {
		t.Fatal("duration cap")
	}
	for _, text := range []string{"one", "two", "three", "마지막 메시지입니다."} {
		board.put(text, a, text)
	}
	stack := board.stacks[a]
	if len(stack) != 3 || stack[0].window.text != "two" {
		t.Fatal("wrong cap or order")
	}
	stack[0].expires = time.Time{}
	board.update()
	if len(board.stacks[a]) != 2 {
		t.Fatal("working message did not expire")
	}
	board.state(true, false)
	for _, m := range board.stacks[a] {
		m.expires = time.Time{}
	}
	board.update()
	if len(board.stacks[a]) != 2 || board.timer != nil {
		t.Fatal("idle messages expired")
	}
	board.state(true, true)
	if len(board.stacks) != 0 {
		t.Fatal("next activity must clear idle bubbles")
	}
	board.reply("1", "hello", true)
	board.reply("1", " world", true)
	board.reply("2", strings.Repeat("가", 300), false)
	replies := board.stacks["right-center"]
	if len(replies) != 2 || replies[0].window.text != "hello world" || len([]rune(replies[1].window.text)) != 300 {
		t.Fatal("reply merge or cap")
	}
	for _, anchor := range []string{"left-center", "center", "right-center"} {
		work := winRect{Left: -5000, Right: -3800, Top: -3000, Bottom: -2200}
		board.layout(anchor, replies, work)
		var rects [2]winRect
		for i, m := range replies {
			ok, _, _ := user32.NewProc("GetWindowRect").Call(m.window.hwnd, uintptr(unsafe.Pointer(&rects[i])))
			if ok == 0 {
				t.Fatal("missing window")
			}
			r := rects[i]
			if anchor == "left-center" && r.Left != work.Left+16 || anchor == "right-center" && r.Right != work.Right-16 || anchor == "center" && (r.Left+r.Right-work.Left-work.Right > 1 || r.Left+r.Right-work.Left-work.Right < -1) {
				t.Fatal(anchor, r)
			}
		}
		if gap := rects[0].Top - rects[1].Bottom; gap != 10 {
			t.Fatal("gap", gap)
		}
		if diff := rects[1].Top + rects[0].Bottom - work.Top - work.Bottom; diff < -1 || diff > 1 {
			t.Fatal("center", diff)
		}
	}
	board.put("hello", a, "hello")
	board.state(false, false)
	if len(board.stacks) != 0 || board.enabled.Load() {
		t.Fatal("voice exit did not clear")
	}
}

func TestInterfaceReplyScope(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	v := &appView{}
	b := &bubbleBoard{view: v, dpi: 96, stacks: make(map[string][]*bubble)}
	defer b.close()
	flush := func() { v.windowProc(0, dispatchMessage, 0, nil) }
	listen := func(name string) { b.voice(voiceState{Status: "listening", ChatID: name}) }
	send := func(chat, text string, delta bool) { b.interfaceReply(chat, "interface-1", text, delta) }
	send("first", "inactive", false)
	b.voice(voiceState{Status: "preparing", ChatID: "first"})
	send("first", "preparing", false)
	listen("first")
	send("other", "unrelated", false)
	send("", "unnamed", false)
	if len(v.queue) != 0 {
		t.Fatal("queued inactive or unrelated text")
	}
	send("first", "One", true)
	listen("first")
	send("first", " two", true)
	if len(b.stacks) != 0 {
		t.Fatal("changed UI before dispatch")
	}
	flush()
	const a = "right-center"
	if len(b.stacks[a]) != 1 || b.stacks[a][0].window.text != "One two" {
		t.Fatal("delta merge")
	}
	send("first", "Final", false)
	flush()
	if b.stacks[a][0].window.text != "Final" {
		t.Fatal("full reply did not replace partial")
	}
	b.dismiss(b.stacks[a][0])
	send("first", "late", true)
	flush()
	if len(b.stacks[a]) != 0 {
		t.Fatal("dismissed message restored")
	}
	send("first", "stale", false)
	listen("second")
	listen("first")
	flush()
	if len(b.stacks[a]) != 0 {
		t.Fatal("stale session")
	}
	send("first", "after exit", false)
	b.state(false, false)
	flush()
	if len(b.stacks[a]) != 0 {
		t.Fatal("delivered after exit")
	}
}
