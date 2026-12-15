package app

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBubbleBoard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	board := &bubbleBoard{view: &appView{}, dpi: 96, stacks: make(map[string][]*bubble)}
	defer board.close()
	const a = "bottom-center"
	if board.accept("hello", a) {
		t.Fatal("accepted outside voice mode")
	}
	board.state(true, true)
	if board.accept("", "top-right") || board.accept("message", "wrong") {
		t.Fatal("bad message accepted")
	}
	for _, name := range []string{"top-left", "top-center", "top-right", "bottom-left", a, "bottom-right"} {
		if !validAnchor(name) {
			t.Fatal(name)
		}
	}
	if bubbleDuration(strings.Repeat("문", 200)) != 20*time.Second {
		t.Fatal("duration cap")
	}
	for _, text := range []string{"one", "two", "three", "마지막 메시지입니다."} {
		board.add(text, a)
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
	board.add("hello", a)
	board.state(false, false)
	if len(board.stacks) != 0 || board.enabled.Load() {
		t.Fatal("voice exit did not clear")
	}
}
