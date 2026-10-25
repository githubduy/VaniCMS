//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach starts the new copy in its own session, so closing the terminal of this copy does not stop it.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
