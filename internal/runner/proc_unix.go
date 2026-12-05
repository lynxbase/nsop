//go:build unix

package runner

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in its own process group, so that a Ctrl-C in the
// terminal reaches only nsop, which lets the current call finish.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
