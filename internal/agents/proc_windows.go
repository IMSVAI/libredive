//go:build windows

// Adapted from imrs-base/internal/server for the authenticated desktop API.
package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// noFollow is 0 on Windows, which has no O_NOFOLLOW; archiveFile removes a
// symlink at the destination before opening it.
const noFollow = 0

// ownProcessGroup: cancelling cmd ends its whole process tree with taskkill,
// the Windows way to reach a CLI's child processes.
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		kill := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
