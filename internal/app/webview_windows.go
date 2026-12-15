package app

import (
	"encoding/json"
	"sync"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var (
	procRegisterClass    = user32.NewProc("RegisterClassExW")
	procCreateWindow     = user32.NewProc("CreateWindowExW")
	procDefWindow        = user32.NewProc("DefWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procPostMessage      = user32.NewProc("PostMessageW")
	procPostQuit         = user32.NewProc("PostQuitMessage")
	procGetMessage       = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procGetClientRect    = user32.NewProc("GetClientRect")
)

type winPoint struct{ X, Y int32 }
type winRect struct{ Left, Top, Right, Bottom int32 }

type windowClass struct {
	Size, Style                        uint32
	Procedure                          uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}

type windowMessage struct {
	Handle         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	Point          winPoint
	Private        uint32
}

const dispatchMessage = 0x8001 // WM_APP + 1
const webviewClass = "LibrediveWebView"

type appView struct {
	hwnd, child       uintptr
	chromium          *edge.Chromium
	minimum           winPoint
	mu                sync.Mutex
	queue             []func()
	closed            bool
	bindings          map[string]func(string)
	localTarget       string
	navigationTimer   *time.Timer
	navigationAttempt uint64
	recoveryShown     bool
	navigationRetried bool
	recoveryStart     string
}

func newAppView(dataPath, windowTitle string, width, height, minWidth, minHeight int) *appView {
	v := &appView{
		chromium: edge.NewChromium(),
		minimum:  winPoint{int32(minWidth), int32(minHeight)},
		bindings: make(map[string]func(string)),
	}
	v.chromium.DataPath = dataPath
	if windowTitle == title {
		v.chromium.SetPermission(edge.CoreWebView2PermissionKindClipboardRead, edge.CoreWebView2PermissionStateAllow)
	}
	v.chromium.MessageCallback = v.receive
	module := windows.Handle(0)
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return nil
	}
	name, _ := windows.UTF16PtrFromString(webviewClass)
	label, _ := windows.UTF16PtrFromString(windowTitle)
	childClass, _ := windows.UTF16PtrFromString("LibrediveWebViewContent")
	class := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Procedure: windows.NewCallback(v.windowProc),
		Instance: uintptr(module), Name: name}
	if atom, _, _ := procRegisterClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return nil
	}
	class.Name = childClass
	if atom, _, _ := procRegisterClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return nil
	}
	const overlappedWindow = 0x00CF0000
	const clipChildren = 0x02000000
	const useDefault = 0x80000000
	v.hwnd, _, _ = procCreateWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(label)),
		overlappedWindow|clipChildren, useDefault, useDefault, uintptr(width), uintptr(height), 0, 0, uintptr(module), 0)
	if v.hwnd == 0 {
		return nil
	}
	v.child, _, _ = procCreateWindow.Call(0, uintptr(unsafe.Pointer(childClass)), 0,
		0x50000000, 0, 0, uintptr(width), uintptr(height), v.hwnd, 0, uintptr(module), 0) // WS_CHILD | WS_VISIBLE
	if v.child == 0 || !v.chromium.Embed(v.child) {
		v.Destroy()
		return nil
	}
	settings, err := v.chromium.GetSettings()
	if err != nil || settings == nil {
		v.Destroy()
		return nil
	}
	if settings.PutAreDefaultContextMenusEnabled(false) != nil || settings.PutAreDevToolsEnabled(false) != nil {
		v.Destroy()
		return nil
	}
	v.layout()
	return v
}

func (v *appView) windowProc(hwnd, msg, wp uintptr, lp unsafe.Pointer) uintptr {
	switch msg {
	case 0x0003, 0x0216: // WM_MOVE, WM_MOVING
		if v.child != 0 && v.chromium.GetController() != nil {
			_ = v.chromium.NotifyParentWindowPositionChanged()
		}
	case 0x0005: // WM_SIZE
		if v.child != 0 && wp != 1 {
			v.layout()
		}
	case 0x0006: // WM_ACTIVATE
		if wp&0xffff != 0 && v.chromium.GetController() != nil {
			v.chromium.Focus()
		}
	case 0x0024: // WM_GETMINMAXINFO
		r, _, _ := procDefWindow.Call(hwnd, msg, wp, uintptr(lp))
		if lp != nil {
			info := (*[5]winPoint)(lp)
			info[3] = v.minimum
		}
		return r
	case 0x0112: // WM_SYSCOMMAND
		if wp&0xfff0 == browserMenuCommand {
			go openVerifiedBase(v.recoveryStart)
			return 0
		}
	case 0x0002: // WM_DESTROY
		if v.navigationTimer != nil {
			v.navigationTimer.Stop()
		}
		v.mu.Lock()
		v.closed = true
		v.queue = nil
		v.mu.Unlock()
		procPostQuit.Call(0)
		return 0
	case dispatchMessage:
		v.mu.Lock()
		queue := v.queue
		v.queue = nil
		v.mu.Unlock()
		for _, f := range queue {
			f()
		}
		return 0
	}
	result, _, _ := procDefWindow.Call(hwnd, msg, wp, uintptr(lp))
	return result
}

func (v *appView) layout() {
	var r winRect
	procGetClientRect.Call(v.hwnd, uintptr(unsafe.Pointer(&r)))
	procSetWindowPos.Call(v.child, 0, 0, 0, uintptr(r.Right), uintptr(r.Bottom), 0x14) // SWP_NOZORDER | SWP_NOACTIVATE
	if v.chromium.GetController() != nil {
		v.chromium.Resize()
	}
}

func (v *appView) Run() {
	var msg windowMessage
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (v *appView) Destroy()            { procDestroyWindow.Call(v.hwnd) }
func (v *appView) Navigate(url string) { v.chromium.Navigate(url) }
func (v *appView) SetHtml(html string) { v.chromium.NavigateToString(html) }

func (v *appView) Dispatch(f func()) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return
	}
	v.queue = append(v.queue, f)
	procPostMessage.Call(v.hwnd, dispatchMessage, 0, 0)
}

func (v *appView) receive(raw string) {
	var message struct {
		Method string
		Value  string
	}
	if json.Unmarshal([]byte(raw), &message) == nil {
		if handler := v.bindings[message.Method]; handler != nil {
			handler(message.Value)
		}
	}
}
