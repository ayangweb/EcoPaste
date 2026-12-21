//go:build unix

package plugin

import (
	"os"
	"os/exec"
	"syscall"
)

// configureProcessAttributes puts the plugin into its own process group so a
// terminate signal also reaches any helper processes it spawned.
func configureProcessAttributes(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// signalProcess sends SIGTERM (or SIGKILL when force is true) to the plugin's
// process group, falling back to the process itself.
func signalProcess(process *os.Process, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(-process.Pid, sig); err == nil {
		return nil
	}
	if force {
		return process.Kill()
	}
	return process.Signal(syscall.SIGTERM)
}
