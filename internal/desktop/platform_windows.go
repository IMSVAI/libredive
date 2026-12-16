package desktop

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// uiLanguage is the user's Windows UI LANGID.
func uiLanguage() uintptr {
	lang, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	return lang
}

// hideWindow keeps a console CLI from flashing a window.
func hideWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
