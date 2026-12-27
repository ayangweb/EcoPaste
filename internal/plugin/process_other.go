//go:build !unix && !windows

package plugin

import (
	"os"
	"os/exec"
)

// processHandle is a no-op on platforms without process groups or Job Objects.
type processHandle struct{}

func prepareProcess(_ *exec.Cmd) *processHandle { return &processHandle{} }

func (h *processHandle) attach(_ *os.Process) {}

func (h *processHandle) close() {}

// signal terminates the process; the manager performs the JSON-RPC graceful
// shutdown before calling this fallback.
func (h *processHandle) signal(process *os.Process, _ bool) error {
	return process.Kill()
}
