package overlay

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAgentEvents(t *testing.T) {
	dir := t.TempDir()
	got := make(chan Event, 8)
	stop, err := Listen(dir, func(e Event) bool { got <- e; return true })
	if err != nil {
		t.Fatal(err)
	}
	if Notify(dir, Event{Action: "keyboard"}) || Notify(dir, Event{X: 10, Y: 3, Width: 10, Height: 12, Action: "click"}) {
		t.Fatal("invalid event accepted")
	}
	for _, kind := range []string{"click", "move", "drag", "scroll", "show_message"} {
		want := Event{3, 4, 10, 12, kind, "안녕하세요", "bottom-left"}
		if !Notify(dir, want) {
			t.Fatal("lost", kind)
		}
		if e := <-got; e != want {
			t.Fatal(e)
		}
	}
	stop()
	if _, err := os.Stat(filepath.Join(dir, "overlay.pipe")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
