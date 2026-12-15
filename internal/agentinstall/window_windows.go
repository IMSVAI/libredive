package agentinstall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

// hideWindow keeps npm and node from flashing a console.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// ownTree readies cmd for endTree.
func ownTree(cmd *exec.Cmd) { hideWindow(cmd) }

// endTree ends cmd and what it started: an adapter is a .cmd, so cmd.exe
// with node and the agent under it, which hold the staged folder open.
func endTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	taskkill := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	hideWindow(taskkill)
	if taskkill.Run() != nil {
		_ = cmd.Process.Kill()
	}
}
