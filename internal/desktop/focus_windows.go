package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unsafe"

	"github.com/IMSVAI/libredive/internal/app"
	"golang.org/x/sys/windows"
)

var (
	user32      = windows.NewLazySystemDLL("user32.dll")
	foreground  = user32.NewProc("GetForegroundWindow")
	activate    = user32.NewProc("SetForegroundWindow")
	windowOwner = user32.NewProc("GetWindowThreadProcessId")
)

type target struct {
	window uintptr
	pid    uint32
}

func owner(hwnd uintptr) uint32 {
	var pid uint32
	windowOwner.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}
func activeWindow() target {
	h, _, _ := foreground.Call()
	return target{h, owner(h)}
}

type approval struct {
	id       string
	allow    map[string]bool
	before   target
	keyboard bool
}

func requestKey(id any) string {
	if raw, ok := id.(json.RawMessage); ok {
		var v any
		if json.Unmarshal(raw, &v) == nil {
			id = v
		}
	}
	return fmt.Sprint(id)
}

// The approval button takes focus away from the editor. Capture the window
// before showing the prompt and restore it only for approved desktop tools.
func (b *Backend) trackApproval(name string, e app.Event) {
	title := strings.ToLower(e.Title)
	if !strings.Contains(title, "libredive") {
		return
	}
	keyboard := strings.Contains(title, "type_text") || strings.Contains(title, "press_key")
	if !keyboard && !strings.Contains(title, "screenshot") {
		return
	}
	a := approval{id: requestKey(e.RequestID), before: activeWindow(), allow: map[string]bool{}, keyboard: keyboard}
	list, _ := e.Options.([]any)
	for _, v := range list {
		option, _ := v.(object)
		if kind := str(option, "kind"); kind == "allow_once" || kind == "allow_always" {
			a.allow[str(option, "optionId")] = true
		}
	}
	if len(list) == 0 {
		a.allow["allow_once"] = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.approvals == nil {
		b.approvals = make(map[string]approval)
	}
	key := name + "/" + a.id
	if _, ok := b.approvals[key]; !ok {
		b.approvals[key] = a
	}
}
func (b *Backend) restoreFocus(name string, q app.Request) error {
	key := name + "/" + requestKey(q.RequestID)
	b.mu.RLock()
	a, ok := b.approvals[key]
	b.mu.RUnlock()
	if !ok || !a.allow[q.OptionID] {
		return nil
	}
	previous := a.before
	now := activeWindow()
	if previous.pid == 0 || previous.pid == uint32(os.Getpid()) || previous == now {
		return nil
	}
	if now.pid != uint32(os.Getpid()) || owner(previous.window) != previous.pid {
		if a.keyboard {
			return errors.New("input target changed, reject this request and click the editor again")
		}
		return nil
	}
	activate.Call(previous.window)
	for range 20 {
		if activeWindow() == previous {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	if a.keyboard {
		return errors.New("could not refocus the editor, reject this request and click the editor again")
	}
	return nil
}
