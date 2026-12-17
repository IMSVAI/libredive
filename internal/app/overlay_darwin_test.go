package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// overlaySelfTest runs the voice overlays through AppKit on the main
// thread (TestMain, LIBREDIVE_TEST_OVERLAY=1). Panels stay transparent
// unless LIBREDIVE_TEST_OVERLAY_VISIBLE=1, and no input is sent.
func overlaySelfTest() error {
	panelsHidden = os.Getenv("LIBREDIVE_TEST_OVERLAY_VISIBLE") != "1"
	if err := initPanels(); err != nil {
		return err
	}
	var runUntil func(objc.ID, objc.SEL, float64) objc.ID
	purego.RegisterLibFunc(&runUntil, purego.RTLD_DEFAULT, "objc_msgSend")
	pump := func(seconds float64) {
		date := runUntil(cls("NSDate"), sel("dateWithTimeIntervalSinceNow:"), seconds)
		cls("NSRunLoop").Send(sel("currentRunLoop")).Send(sel("runUntilDate:"), date)
	}
	app := cls("NSApplication").Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 1) // accessory: no Dock icon
	v := &macView{bindings: map[string]func(string){}}
	current = v
	defer func() { current = nil }()

	work := workArea()
	inside := func(r nsRect) bool {
		return r.Size.W > 0 && r.Size.H > 0 && r.Origin.X >= work.Origin.X-0.5 && r.Origin.Y >= work.Origin.Y-0.5 &&
			r.Origin.X+r.Size.W <= work.Origin.X+work.Size.W+0.5 && r.Origin.Y+r.Size.H <= work.Origin.Y+work.Size.H+0.5
	}

	board := newMacBoard(v)
	defer board.close()
	board.voice(voiceState{Status: "listening", ChatID: "chat"})
	long := strings.Repeat("안녕하세요, 이것은 **긴** 답변입니다. ", 60)
	board.reply("r1", long, false)
	board.reply("r2", "짧은 답", false)
	if len(board.stack) != 2 {
		return fmt.Errorf("stack has %d bubbles", len(board.stack))
	}
	older, newer := board.stack[0], board.stack[1]
	if !inside(older.bounds) || !inside(newer.bounds) {
		return fmt.Errorf("bubbles outside the work area %+v: %+v %+v", work, older.bounds, newer.bounds)
	}
	if newer.bounds.Origin.Y <= older.bounds.Origin.Y {
		return fmt.Errorf("newest bubble should be on top: %+v below %+v", newer.bounds, older.bounds)
	}
	if !strings.HasSuffix(older.p.text, "…") || strings.Contains(older.p.text, "**") {
		return fmt.Errorf("long reply not ellipsized as plain text: %q", older.p.text[:min(40, len(older.p.text))])
	}
	if older.bounds.Size.W > bubbleWidth+0.5 {
		return fmt.Errorf("bubble too wide: %v", older.bounds.Size.W)
	}
	// A streamed delta extends the same bubble.
	board.reply("r2", " 이어서", true)
	if len(board.stack) != 2 || newer.raw != "짧은 답 이어서" {
		return fmt.Errorf("delta did not extend the bubble: %q", newer.raw)
	}
	// Replies from another goroutine reach the main thread.
	go board.interfaceReply("chat", "r3", "다른 스레드", false)
	deadline := time.Now().Add(2 * time.Second)
	for len(board.stack) < 3 && time.Now().Before(deadline) {
		pump(0.05)
	}
	if len(board.stack) != 3 {
		return fmt.Errorf("reply from a goroutine did not arrive")
	}
	board.dismiss(board.stack[0])
	if len(board.stack) != 2 || !board.dismissed["r1"] {
		return fmt.Errorf("dismiss failed")
	}
	// Running fades: expired bubbles go.
	board.state(true, true)
	if len(board.stack) != 0 {
		return fmt.Errorf("running should clear old bubbles, have %d", len(board.stack))
	}

	voice := newMacVoice(func() {})
	defer voice.destroy()
	if !voice.show(voiceState{Status: "listening", Running: true, Partial: "지금 음성으로 입력하고 있는 꽤 긴 문장의 마지막 부분입니다",
		Tools: []struct{ Kind, Text string }{{"execute", "go test ./..."}}}) {
		return fmt.Errorf("voice badge did not show")
	}
	for _, p := range voice.panels() {
		if !inside(p.frame) {
			return fmt.Errorf("voice panel outside the work area: %+v (%q)", p.frame, p.text)
		}
	}
	if voice.caption.text != "Running command…" || !strings.HasPrefix(voice.transcript.text, "…") {
		return fmt.Errorf("caption %q transcript %q", voice.caption.text, voice.transcript.text)
	}
	pump(0.2)
	voice.hide()

	var answered string
	approval := newMacApproval(func(key, option string) { answered = key + ":" + option })
	defer approval.destroy()
	approval.show(approvalPrompt{Key: "k", Title: "Run `rm -rf build`?", Options: []struct{ OptionID, Name string }{{"allow", "Allow once"}, {"reject", "Reject"}}})
	if len(approval.rows) != 2 || !inside(approval.p.frame) {
		return fmt.Errorf("approval card: %d rows, frame %+v", len(approval.rows), approval.p.frame)
	}
	for _, r := range approval.rows {
		if !inside(r.frame) || r.frame.Origin.Y < approval.p.frame.Origin.Y {
			return fmt.Errorf("approval row outside the card: %+v in %+v", r.frame, approval.p.frame)
		}
	}
	approval.choose("allow")
	if answered != "k:allow" || len(approval.rows) != 0 {
		return fmt.Errorf("approval answer %q", answered)
	}

	// CG top-left points to AppKit bottom-left.
	primary := sendGetRect(cls("NSScreen").Send(sel("screens")).Send(sel("firstObject")), sel("frame"))
	if p := fromCG(10, 0); p.X != 10 || p.Y != primary.Size.H {
		return fmt.Errorf("fromCG(10,0) = %+v, primary %+v", p, primary)
	}
	pump(0.2)
	return nil
}
