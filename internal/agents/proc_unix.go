//go:build !windows

// Adapted from imrs-base/internal/server (proc_unix.go).

package agents

import (
	"os/exec"
	"syscall"
)

// noFollow refuses to open through a symlink at the last path component.
const noFollow = syscall.O_NOFOLLOW

// ownProcessGroup starts cmd in its own process group, and cancelling it
// kills the whole group (a CLI's helpers too).
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
