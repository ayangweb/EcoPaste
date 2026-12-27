//go:build windows

package plugin

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processHandle owns the Job Object that contains a plugin process tree. The
// job is configured with KILL_ON_JOB_CLOSE so helpers spawned by a plugin are
// cleaned up even if the plugin itself crashes or is force terminated.
type processHandle struct {
	mu  sync.Mutex
	job windows.Handle
}

// prepareProcess hides the console window of console-subsystem plugins and
// creates a Job Object for the process tree.
func prepareProcess(cmd *exec.Cmd) *processHandle {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	handle := &processHandle{}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return handle
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return handle
	}
	handle.job = job
	return handle
}

func (h *processHandle) attach(process *os.Process) {
	if h == nil || process == nil {
		return
	}
	h.mu.Lock()
	job := h.job
	h.mu.Unlock()
	if job == 0 {
		return
	}
	processHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(process.Pid),
	)
	if err != nil {
		return
	}
	defer windows.CloseHandle(processHandle)
	// Failing to assign (for example when the host itself runs in a job that
	// does not allow nested jobs) falls back to terminating the main process.
	_ = windows.AssignProcessToJobObject(job, processHandle)
}

func (h *processHandle) signal(process *os.Process, _ bool) error {
	if h != nil {
		h.mu.Lock()
		job := h.job
		h.mu.Unlock()
		if job != 0 {
			if err := windows.TerminateJobObject(job, 1); err == nil {
				return nil
			}
		}
	}
	if process == nil {
		return nil
	}
	return process.Kill()
}

func (h *processHandle) close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	job := h.job
	h.job = 0
	h.mu.Unlock()
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
}
