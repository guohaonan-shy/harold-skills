//go:build unix

package console

import (
	"os/exec"
	"syscall"
)

// detach puts the command in a session of its own, so it outlives dyna and the shell that ran it.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
