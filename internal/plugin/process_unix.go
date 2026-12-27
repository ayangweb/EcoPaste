//go:build unix

package plugin

import (
	"os"
	"os/exec"
	"syscall"
)

// processHandle carries the process group used to terminate a plugin and any
// helper processes it spawned.
type processHandle struct{}

// prepareProcess puts the plugin into its own process group.
func prepareProcess(cmd *exec.Cmd) *processHandle {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return &processHandle{}
}

func (h *processHandle) attach(_ *os.Process) {}

func (h *processHandle) close() {}

// signal sends SIGTERM (or SIGKILL when force is true) to the plugin's process
// group, falling back to the process itself.
func (h *processHandle) signal(process *os.Process, force bool) error {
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
