//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// detach starts the new copy with no console of its own, so closing the window of this copy does not stop it.
func detach(cmd *exec.Cmd) {
	const detachedProcess, newProcessGroup = 0x00000008, 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | newProcessGroup}
}
