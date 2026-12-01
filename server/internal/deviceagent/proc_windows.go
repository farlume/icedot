//go:build windows

package deviceagent

import "os/exec"

func setProcAttrs(cmd *exec.Cmd) {}

// Windows has no interrupt signal to send to another process.
func interrupt(cmd *exec.Cmd) { kill(cmd) }

func kill(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
