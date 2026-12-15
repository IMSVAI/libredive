package desktop

import (
	"github.com/IMSVAI/libredive/internal/app"
	"testing"
)

func TestSTTAnnotation(t *testing.T) {
	for stt, want := range map[bool]string{false: "hello", true: "[STT] hello"} {
		p, err := prompt(app.Request{Text: "hello", STT: stt})
		if err != nil || p[0]["text"] != want {
			t.Fatal(p, err)
		}
	}
}
