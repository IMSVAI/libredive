//go:build windows

package app

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"unsafe"

	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW      = user32.NewProc("FindWindowW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procSetForegroundWin = user32.NewProc("SetForegroundWindow")
	procSendMessageW     = user32.NewProc("SendMessageW")
	procLoadImageW       = user32.NewProc("LoadImageW")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procSetDPIAware      = user32.NewProc("SetProcessDPIAware")
	procGetDpiForSystem  = user32.NewProc("GetDpiForSystem")
	procSystemParameters = user32.NewProc("SystemParametersInfoW")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procMessageBox       = user32.NewProc("MessageBoxW")
	procSetAppID         = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
)

const title = "Libredive"

func window(ctx context.Context, start string, b Backend) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// One window: a second start brings the first one forward.
	name, _ := windows.UTF16PtrFromString(`Local\LibrediveApp`)
	mutex, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		focusRunning()
		return nil
	}
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if self, err := os.Executable(); err == nil {
		if err := refreshIcon(filepath.Join(filepath.Dir(self), "Libredive.ico")); err != nil {
			log.Printf("Could not refresh the shortcut icon: %v", err)
		}
	}
	// Its own taskbar button, apart from browsers.
	if id, err := windows.UTF16PtrFromString("Libredive.App"); err == nil && procSetAppID.Find() == nil {
		_, _, _ = procSetAppID.Call(uintptr(unsafe.Pointer(id)))
	}
	// Looked up first: without the runtime go-webview2 leaves an empty
	// window behind.
	version, err := webviewloader.GetInstalledVersion()
	switch {
	case err != nil:
		return openElsewhere(ctx, start, "WebView2: "+err.Error())
	case version == "":
		return openElsewhere(ctx, start, "WebView2 Runtime: not installed")
	}
	// No manifest: without this Windows stretches the window, blurred.
	_, _, _ = procSetDPIAware.Call()
	dpi := 96
	if procGetDpiForSystem.Find() == nil {
		if value, _, _ := procGetDpiForSystem.Call(); value != 0 {
			dpi = int(value)
		}
	}
	var work struct{ Left, Top, Right, Bottom int32 }
	_, _, _ = procSystemParameters.Call(0x0030, 0, uintptr(unsafe.Pointer(&work)), 0) // SPI_GETWORKAREA
	x, y, width, height := placeWindow(int(work.Left), int(work.Top), int(work.Right-work.Left), int(work.Bottom-work.Top), dpi)
	local := os.Getenv("LOCALAPPDATA")
	view := newAppView(filepath.Join(local, "libredive", "app"), title, width, height,
		min(420*dpi/96, width), min(480*dpi/96, height))
	if view == nil {
		// The runtime is there and gave no window; the library logged why.
		return openElsewhere(ctx, start, "WebView2 "+version+": no window")
	}
	defer view.Destroy()
	setIcon(view.hwnd)
	defer view.overlays(dpi, start, b)()
	// Placed here, not with go-webview2's Center, which puts the title bar
	// off the top of a screen shorter than the window.
	_, _, _ = procSetWindowPos.Call(view.hwnd, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x0004) // SWP_NOZORDER
	view.bindings["immerseOpenExternal"] = func(link string) {
		if away := external(start, link); away != "" {
			openInBrowser(away)
		}
	}
	view.installRecovery(start)
	// Let Windows lay out the caption above the WebView client area.
	procShowWindow.Call(view.hwnd, 5) // SW_SHOW
	view.showController()
	view.chromium.Init(shim)
	view.SetHtml(waitingPage("en", "Opening Libredive", "Waiting for the local app on this PC."))
	view.Dispatch(func() { view.navigateLocal(start) })
	// The updater invokes quit after flushing the successful apply response.
	hwnd := view.hwnd
	stop := context.AfterFunc(ctx, func() { procPostMessage.Call(hwnd, 0x0010, 0, 0) }) // WM_CLOSE
	defer stop()
	view.Run()
	return nil
}
func system32(name string) string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", name)
}

func openInBrowser(link string) {
	_ = exec.Command(system32("rundll32.exe"), "url.dll,FileProtocolHandler", link).Start()
}
func openElsewhere(ctx context.Context, link, reason string) error {
	message("Libredive could not use WebView2. Opening Microsoft Edge instead.\n\n" + reason)
	for _, dir := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		if dir == "" {
			continue
		}
		edge := filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(edge); err == nil {
			// The in-process HTTP server must outlive the fallback window.
			profile, err := os.MkdirTemp("", "libredive-edge-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(profile)
			return exec.CommandContext(ctx, edge, "--user-data-dir="+profile, "--no-first-run", "--disable-background-mode", "--app="+link).Run()
		}
	}
	return errors.New("Microsoft Edge was not found")
}
func focusRunning() {
	class, _ := windows.UTF16PtrFromString(webviewClass)
	name, _ := windows.UTF16PtrFromString(title)
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)))
	if hwnd == 0 {
		return
	}
	_, _, _ = procShowWindow.Call(hwnd, 9) // SW_RESTORE
	_, _, _ = procSetForegroundWin.Call(hwnd)
}

// setIcon loads the same image group Explorer reads from the executable.
func setIcon(hwnd uintptr) {
	var module windows.Handle
	if hwnd == 0 || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module) != nil {
		return
	}
	for _, size := range []struct{ which, metric uintptr }{{0, 49}, {1, 11}} { // ICON_SMALL/SM_CXSMICON, ICON_BIG/SM_CXICON
		px, _, _ := procGetSystemMetrics.Call(size.metric)
		icon, _, _ := procLoadImageW.Call(uintptr(module), 1, 1, px, px, 0x8000) // resource ID 1, IMAGE_ICON, LR_SHARED
		if icon != 0 {
			_, _, _ = procSendMessageW.Call(hwnd, 0x0080, size.which, icon) // WM_SETICON
		}
	}
}

// message is a message box, for when there is no window of the app's own.
func message(text string) {
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	caption, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	_, _, _ = procMessageBox.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(caption)), 0x40|0x10000) // MB_ICONINFORMATION|MB_SETFOREGROUND
}
