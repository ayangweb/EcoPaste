//go:build !unix

package plugin

import (
	"os"
	"os/exec"
)

// configureProcessAttributes is a no-op on platforms without process groups.
// Windows Job Objects can be wired in here when EcoPaste starts shipping
// plugin support on Windows without changing the manager.
func configureProcessAttributes(_ *exec.Cmd) {}

// signalProcess terminates the process; non-Unix platforms have no portable
// graceful signal, so the manager always performs the JSON-RPC graceful
// shutdown before calling this.
func signalProcess(process *os.Process, _ bool) error {
	return process.Kill()
}
