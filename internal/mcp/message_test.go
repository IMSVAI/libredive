package mcp

import (
	"github.com/IMSVAI/libredive/internal/overlay"
	"strings"
	"testing"
)

func TestShowMessage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LIBREDIVE_STATE", dir)
	stop, err := overlay.Listen(dir, func(e overlay.Event) bool { return e.Action == "show_message" && e.Text == "hello" })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	d := desktop{}
	for _, p := range []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"} {
		out, err := d.call("show_message", object{"text": "hello", "position": p})
		if err != nil || !strings.Contains(out[0]["text"].(string), p) {
			t.Fatal(p, err)
		}
	}
	for _, txt := range []string{"", strings.Repeat("가", 161), "unavailable"} {
		if _, err = d.call("show_message", object{"text": txt, "position": "top-left"}); err == nil {
			t.Fatal("accepted", txt)
		}
	}
	if d.c != nil {
		t.Fatal("opened VNC")
	}
}
