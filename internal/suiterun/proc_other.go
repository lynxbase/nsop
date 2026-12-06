//go:build !unix

package suiterun

import "os/exec"

type signal int

const (
	termSignal signal = iota
	killSignal
)

func setGroup(cmd *exec.Cmd) {}

// signalGroup kills the harness; without process groups, what it started
// is left to it.
func signalGroup(cmd *exec.Cmd, sig signal) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
