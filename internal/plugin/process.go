package plugin

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"
)

// pluginProcess wraps one spawned plugin executable. Plugins are isolated in
// their own OS process; the host only shares the JSON-RPC pipes and redirects
// the plugin's stderr into a per-plugin log file.
type pluginProcess struct {
	cmd     *exec.Cmd
	handle  *processHandle
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	logFile *lumberjack.Logger

	exitCh   chan struct{}
	exitMu   sync.Mutex
	exitErr  error
	killOnce sync.Once
}

func startPluginProcess(entryPath, dir string, env []string, logDir, logName string) (*pluginProcess, error) {
	cmd := exec.Command(entryPath)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	handle := prepareProcess(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}

	var stderr io.Writer = io.Discard
	var logFile *lumberjack.Logger
	if logDir != "" {
		if err := os.MkdirAll(logDir, 0o700); err == nil {
			logFile = &lumberjack.Logger{
				Filename:   filepath.Join(logDir, logName+".log"),
				MaxSize:    1, // megabytes
				MaxBackups: 2,
				LocalTime:  true,
			}
			stderr = logFile
		}
	}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		if logFile != nil {
			_ = logFile.Close()
		}
		handle.close()
		return nil, fmt.Errorf("start plugin executable: %w", err)
	}
	handle.attach(cmd.Process)
	proc := &pluginProcess{
		cmd:     cmd,
		handle:  handle,
		stdin:   stdin,
		stdout:  stdout,
		logFile: logFile,
		exitCh:  make(chan struct{}),
	}
	go func() {
		err := cmd.Wait()
		proc.exitMu.Lock()
		proc.exitErr = err
		proc.exitMu.Unlock()
		close(proc.exitCh)
	}()
	return proc, nil
}

// Exited reports whether the process has exited.
func (p *pluginProcess) Exited() bool {
	select {
	case <-p.exitCh:
		return true
	default:
		return false
	}
}

// WaitTimeout waits up to timeout for exit and returns the exit error.
func (p *pluginProcess) WaitTimeout(timeout time.Duration) (bool, error) {
	select {
	case <-p.exitCh:
		return true, p.Err()
	case <-time.After(timeout):
		return false, nil
	}
}

// Err returns the exit error after the process has exited.
func (p *pluginProcess) Err() error {
	p.exitMu.Lock()
	defer p.exitMu.Unlock()
	return p.exitErr
}

// Terminate asks the process to stop, waits for grace, then kills the process
// (or process group on Unix). Safe to call multiple times.
func (p *pluginProcess) Terminate(grace time.Duration) {
	p.killOnce.Do(func() {
		if p.Exited() || p.cmd.Process == nil {
			return
		}
		_ = p.handle.signal(p.cmd.Process, false)
		if exited, _ := p.WaitTimeout(grace); exited {
			return
		}
		_ = p.handle.signal(p.cmd.Process, true)
		_, _ = p.WaitTimeout(2 * time.Second)
	})
}

// Kill terminates the process immediately.
func (p *pluginProcess) Kill() {
	if p.cmd.Process != nil {
		_ = p.handle.signal(p.cmd.Process, true)
	}
}

// Close releases pipes and the log file after the process exited.
func (p *pluginProcess) Close() {
	_ = p.stdin.Close()
	_ = p.stdout.Close()
	if p.logFile != nil {
		_ = p.logFile.Close()
	}
	p.handle.close()
}
