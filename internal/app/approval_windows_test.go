package app

import (
	"encoding/json"
	"runtime"
	"testing"
	"unsafe"
)

func TestVoiceApprovalCard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var answers []string
	c := newApprovalCard(96, func(k, id string) { answers = append(answers, k+id) })
	defer c.destroy()
	var p approvalPrompt
	if err := json.Unmarshal([]byte(`{"key":"1","title":"Test approval","approve":"yes","reject":"no","options":[{"optionId":"yes","name":"Allow once"},{"optionId":"always","name":"Allow always"},{"optionId":"no","name":"Reject"}]}`), &p); err != nil {
		t.Fatal(err)
	}
	c.show(p)
	o := c.window
	var affinity uint32
	user32.NewProc("GetWindowDisplayAffinity").Call(o.hwnd, uintptr(unsafe.Pointer(&affinity)))
	if affinity != 17 || c.prompt.Key != "1" {
		t.Fatal("window", affinity)
	}
	t.Log("registered", c.tab, c.esc)
	old := c.serial
	if c.tab {
		o.proc(o.hwnd, 0x312, old, 0)
	} else {
		c.click(25, 120)
	}
	if c.tab || c.esc || c.prompt.Key != "" {
		t.Fatal("not released")
	}
	p.Key = "2"
	c.show(p)
	o.proc(o.hwnd, 0x312, old, 0)
	c.click(25, 160)
	p.Key = "3"
	c.show(p)
	if c.esc {
		o.proc(o.hwnd, 0x312, c.serial+1, 0)
	} else {
		c.choose(false)
	}
	if len(answers) != 3 || answers[0] != "1yes" || answers[1] != "2always" || answers[2] != "3no" {
		t.Fatal(answers)
	}
}
