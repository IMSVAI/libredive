package app

import (
	"fmt"
	"log"
	"net/url"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

const browserMenuCommand = 0x1100

func (v *appView) installRecovery(start string) {
	v.recoveryStart = start
	menu, _, _ := user32.NewProc("GetSystemMenu").Call(v.hwnd, 0)
	if menu != 0 {
		label, _ := windows.UTF16PtrFromString("Open Libredive in browser")
		user32.NewProc("AppendMenuW").Call(menu, 0, browserMenuCommand, uintptr(unsafe.Pointer(label)))
	}
	v.chromium.NavigationCompletedCallback = v.navigationCompleted
	v.bindings["immerseLocalPageReady"] = func(value string) {
		if v.localTarget == "" || value != strconv.FormatUint(v.navigationAttempt, 10) {
			return
		}
		v.navigationTimer.Stop()
		v.localTarget = ""
		log.Print("WebView2: local page mounted")
	}
}

func (v *appView) navigateLocal(target string) {
	if v.localTarget != target {
		v.navigationRetried = false
	}
	v.localTarget = target
	if v.navigationTimer != nil {
		v.navigationTimer.Stop()
	}
	v.navigationAttempt++
	attempt := v.navigationAttempt
	v.navigationTimer = time.AfterFunc(12*time.Second, func() {
		v.Dispatch(func() {
			if v.navigationAttempt == attempt && v.localTarget != "" {
				v.navigationFailed("local page readiness timeout")
			}
		})
	})
	log.Print("WebView2: requesting local page navigation")
	v.Navigate(target)
}

func (v *appView) navigationCompleted(_ *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
	// IUnknown occupies slots 0–2. The library exposes the event but
	// provides no getters for these two properties.
	object := unsafe.Pointer(args)
	table := *(**[5]uintptr)(object)
	var success, status int32
	hr, _, _ := syscall.SyscallN(table[3], uintptr(object), uintptr(unsafe.Pointer(&success)))
	statusHR, _, _ := syscall.SyscallN(table[4], uintptr(object), uintptr(unsafe.Pointer(&status)))
	log.Printf("WebView2: navigation completed success=%t status=%d HRESULT=%08x/%08x", success != 0, status, uint32(hr), uint32(statusHR))
	v.reportController()
	// Replacing the initial waiting document can cancel its navigation.
	if int32(hr) < 0 || int32(statusHR) < 0 || status == 14 || v.localTarget == "" {
		return
	}
	attempt := v.navigationAttempt
	v.Dispatch(func() {
		if v.navigationAttempt != attempt || v.localTarget == "" {
			return
		}
		if success == 0 {
			return // The readiness deadline covers failures, including superseded loads.
		}
		target, err := url.Parse(v.localTarget)
		if err != nil {
			return
		}
		v.chromium.Eval(fmt.Sprintf(`(() => {
			if (location.origin !== %q) return;
			const ready = () => {
				if (!document.getElementById("root")?.firstElementChild) return false;
				requestAnimationFrame(() => requestAnimationFrame(() => {
					window.chrome.webview.postMessage(JSON.stringify({method:"immerseLocalPageReady", value:%q}));
				}));
				return true;
			};
			if (ready()) return;
			const observer = new MutationObserver(() => { if (ready()) observer.disconnect(); });
			observer.observe(document.body, {childList:true, subtree:true});
			setTimeout(() => observer.disconnect(), 12000);
		})();`, target.Scheme+"://"+target.Host, strconv.FormatUint(attempt, 10)))
	})
}

func (v *appView) showController() {
	controller := unsafe.Pointer(v.chromium.GetController())
	table := *(**[5]uintptr)(controller)
	hr, _, _ := syscall.SyscallN(table[4], uintptr(controller), 1)
	log.Printf("WebView2: setting controller visible HRESULT=%08x", uint32(hr))
	v.reportController()
}

func (v *appView) reportController() {
	controller := unsafe.Pointer(v.chromium.GetController())
	table := *(**[7]uintptr)(controller)
	var visible int32
	var bounds winRect
	visibilityHR, _, _ := syscall.SyscallN(table[3], uintptr(controller), uintptr(unsafe.Pointer(&visible)))
	boundsHR, _, _ := syscall.SyscallN(table[5], uintptr(controller), uintptr(unsafe.Pointer(&bounds)))
	log.Printf("WebView2: controller visible=%t bounds=%+v HRESULT=%08x/%08x", visible != 0, bounds, uint32(visibilityHR), uint32(boundsHR))
}

func (v *appView) navigationFailed(reason string) {
	log.Printf("WebView2: %s", reason)
	v.reportController()
	if !v.navigationRetried {
		v.navigationRetried = true
		v.layout()
		v.showController()
		v.navigateLocal(v.localTarget)
		return
	}
	v.navigationTimer.Stop()
	v.localTarget = ""
	if v.recoveryShown {
		return
	}
	v.recoveryShown = true
	text, _ := windows.UTF16PtrFromString("Libredive could not display its page. Open Libredive in your browser?")
	caption, _ := windows.UTF16PtrFromString(title)
	answer, _, _ := procMessageBox.Call(v.hwnd, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), 0x10000|0x30|4) // foreground, warning, Yes/No
	if answer == 6 {
		go openVerifiedBase(v.recoveryStart)
	}
}
func openVerifiedBase(start string) { openInBrowser(start) }
