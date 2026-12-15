package app

import (
	"encoding/json"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestVoicePresentation(t *testing.T) {
	for _, tc := range []struct{ data, label, detail string }{
		{`{"status":"preparing","running":true}`, "Preparing voice…", ""},
		{`{"running":false,"tools":[{"kind":"execute","text":"stale"}]}`, "Listening…", ""},
		{`{"running":true}`, "Thinking…", ""},
		{`{"running":true,"tools":[{"kind":"execute","text":"go test ./..."}]}`, "Running command…", "Running command…\ngo test ./..."},
		{`{"running":true,"tools":[{"kind":"edit","text":"one.go\ntwo.go"}]}`, "Editing file…", "Editing file…\none.go\ntwo.go"},
		{`{"running":true,"tools":[{"kind":"read","text":"hidden"}]}`, "Thinking…", ""},
	} {
		var s voiceState
		if err := json.Unmarshal([]byte(tc.data), &s); err != nil {
			t.Fatal(err)
		}
		if l, d := s.presentation(); l != tc.label || d != tc.detail {
			t.Fatalf("%s: got %q %q", tc.data, l, d)
		}
	}
	if pulseAlpha(0) != 220 || pulseAlpha(time.Second) != 120 || pulseAlpha(2*time.Second) != 220 {
		t.Fatal("pulse cycle")
	}
}

func TestVoiceWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	stopped := false
	w := newVoiceWidget(96, func() { stopped = true })
	defer w.destroy()
	for _, o := range []*overlay{w.icon, w.transcript, w.tool, w.caption, w.exit} {
		if o.hwnd == 0 {
			t.Fatal("missing native voice layer")
		}
		style, _, _ := user32.NewProc("GetWindowLongW").Call(o.hwnd, ^uintptr(19))
		if style&0x08080088 != 0x08080088 || (style&32 == 0) != (o == w.exit) {
			t.Fatalf("style %#x", style)
		}
		var affinity uint32
		ok, _, _ := user32.NewProc("GetWindowDisplayAffinity").Call(o.hwnd, uintptr(unsafe.Pointer(&affinity)))
		t.Logf("window affinity ok=%d value=%#x", ok, affinity)
		o.proc(o.hwnd, 0x201, 0, 0)
		if stopped != (o == w.exit) {
			t.Fatal("only exit should stop voice")
		}
	}
	if !w.show(voiceState{Partial: "  첫번째\n두번째 "}) || w.transcript.text != "첫번째 두번째" {
		t.Fatal("partial")
	}
	if !w.show(voiceState{}) || w.transcript.text != "" {
		t.Fatal("stale partial")
	}
	if transcriptTail("1234567890123456789012가") != "…234567890123456789012가" {
		t.Fatal("tail")
	}
	w.icon.pulse(true)
	if w.icon.pulseStart.IsZero() {
		t.Fatal("not pulsing")
	}
	w.hide()
	if !w.icon.pulseStart.IsZero() {
		t.Fatal("timer active after hide")
	}
}
