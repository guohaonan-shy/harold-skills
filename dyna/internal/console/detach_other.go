//go:build !unix

package console

import "os/exec"

// detach does nothing where there are no sessions to start one in.
func detach(cmd *exec.Cmd) {}
