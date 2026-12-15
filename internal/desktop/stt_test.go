package desktop

import (
	"github.com/IMSVAI/libredive/internal/app"
	"testing"
)

func TestSTTAnnotation(t *testing.T) {
	if p, err := prompt(app.Request{Text: "[BLANK_AUDIO] (keyboard clicking)", STT: true}); err == nil || len(p) != 0 {
		t.Fatal("sent noise", p)
	}
	for stt, want := range map[bool]string{true: "[STT] 열어 줘" + voiceReminder, false: "열어 (click) 줘"} {
		p, err := prompt(app.Request{Text: "열어 (click) 줘", STT: stt})
		if err != nil || p[0]["text"] != want {
			t.Fatal(p, err)
		}
	}
	for stt, want := range map[bool]string{false: "hello", true: "[STT] hello" + voiceReminder} {
		p, err := prompt(app.Request{Text: "hello", STT: stt})
		if err != nil || p[0]["text"] != want {
			t.Fatal(p, err)
		}
	}
}
