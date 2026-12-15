//go:build windows

package main

// The setup screen's window: WebView2, as the libredive window (app/) is.
// Where that is missing the installer uses the plain wizard
// (gui_windows.go).

import (
	"os/exec"
	"path/filepath"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const (
	scClose        = 0xF060
	mfGrayed       = 0x0001
	mfEnabled      = 0x0000
	swpNoZOrder    = 0x0004
	spiGetWorkArea = 0x0030
)

var (
	procGetSystemMenu  = user32.NewProc("GetSystemMenu")
	procEnableMenuItem = user32.NewProc("EnableMenuItem")
	procSetWindowPos   = user32.NewProc("SetWindowPos")
	procGetWindowRect  = user32.NewProc("GetWindowRect")
)

// webViewAvailable looks before a window is made: go-webview2 leaves an
// empty one behind when there is no runtime.
func webViewAvailable() bool {
	version, err := webviewloader.GetInstalledVersion()
	return err == nil && version != ""
}

// runSetupView is the setup screen. If WebView2 fails after all, the plain
// wizard starts as a process of its own, since the half-made window has
// this thread's message queue.
func runSetupView(in *installer, opts options) int {
	folder := "setup"
	w := newWizard(in, opts)
	dpi := systemDPI()
	width, height := 760*dpi/96, 540*dpi/96
	view := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      filepath.Join(in.sys.localAppData(), "libredive", folder),
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: w.tr(wizardTitle), Width: uint(width), Height: uint(height)},
	})
	if view == nil {
		return startPlainWizard(in, opts)
	}
	hwnd := windows.HWND(view.Window())
	view.SetSize(int(width), int(height), webview2.HintFixed)
	centerWindow(hwnd)
	setWindowIcon(in, hwnd, dpi)

	s := newSetup(in, w,
		func() { _, _, _ = procPostMessageW.Call(uintptr(hwnd), wmClose, 0, 0) },
		func(busy bool) {
			state := uintptr(mfEnabled)
			if busy {
				state = mfGrayed
			}
			menu, _, _ := procGetSystemMenu.Call(uintptr(hwnd), 0)
			_, _, _ = procEnableMenuItem.Call(menu, scClose, state)
		})

	for name, call := range map[string]any{
		"setupStatus":  s.view,
		"setupShow":    s.show,
		"setupInstall": s.begin,
		"setupCancel":  s.cancel,
		"setupFinish":  func(open bool) { go s.finish(open) },
		"setupLanguage": func(tag string) {
			view.SetTitle(s.setLanguage(tag))
		},
		"setupNext": s.nextFirewall,
	} {
		if err := view.Bind(name, call); err != nil {
			return startPlainWizard(in, opts)
		}
	}
	view.SetHtml(setupPage(in))
	view.Run()
	// Never leave an install half done.
	s.work.Wait()
	if w.page == pageDone && w.err != nil {
		return 1
	}
	return 0
}

func startPlainWizard(in *installer, opts options) int {
	self, err := in.sys.executable()
	if err != nil {
		return 1
	}
	if exec.Command(self, plainWizardArgs(opts)...).Start() != nil {
		return 1
	}
	return 0
}

func centerWindow(hwnd windows.HWND) {
	var work, window rect
	if ok, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0); ok == 0 {
		return
	}
	if ok, _, _ := procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&window))); ok == 0 {
		return
	}
	width := min(window.Right-window.Left, work.Right-work.Left)
	height := min(window.Bottom-window.Top, work.Bottom-work.Top)
	x := work.Left + (work.Right-work.Left-width)/2
	y := work.Top + (work.Bottom-work.Top-height)/2
	_, _, _ = procSetWindowPos.Call(uintptr(hwnd), 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), swpNoZOrder)
}
