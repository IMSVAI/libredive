//go:build !windows

package agentinstall

import (
	"os/exec"
	"syscall"
)

func hideWindow(*exec.Cmd) {}

// ownTree readies cmd for endTree.
func ownTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// endTree ends cmd and what it started.
func endTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
