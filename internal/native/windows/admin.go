//go:build windows

package windows

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	win "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// LegacyAdminTaskName is the fixed task name used by EcoPaste 1.x.
	LegacyAdminTaskName = "EcoPasteAdmin"
	schtasksTimeout     = 10 * time.Second
)

// AdminTaskName isolates tasks by app identity (prod/dev) and Windows user.
func AdminTaskName(appID, userSID string) string {
	sum := sha256.Sum256([]byte(appID + "|" + strings.ToLower(userSID)))
	return "EcoPasteAdmin-" + hex.EncodeToString(sum[:8])
}

// IsElevated reports whether the current process token has administrator rights.
func IsElevated() bool {
	return win.GetCurrentProcessToken().IsElevated()
}

// CurrentUserSID returns the current process user's string SID.
func CurrentUserSID() (string, error) {
	user, err := win.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("read token user: %w", err)
	}
	if user == nil || user.User.Sid == nil {
		return "", errors.New("token user has no SID")
	}
	sid := user.User.Sid.String()
	if sid == "" {
		return "", errors.New("convert token user SID")
	}
	return sid, nil
}

// LaunchArguments returns the original process command line parts. NSGo
// removes its own flags from os.Args during init, so reading the Win32 command
// line preserves markers such as --nsgo-launched-at-login for startup decisions.
func LaunchArguments() []string {
	if rawPtr := win.GetCommandLine(); rawPtr != nil {
		raw := win.UTF16PtrToString(rawPtr)
		if parts, err := win.DecomposeCommandLine(raw); err == nil && len(parts) > 0 {
			return parts
		}
	}
	return append([]string(nil), os.Args...)
}

// EnsureAdminTask creates or replaces the highest-privilege task.
func EnsureAdminTask(ctx context.Context, spec AdminTaskSpec) error {
	xmlData, err := buildAdminTaskXML(spec, true)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "ecopaste-admin-task-*.xml")
	if err != nil {
		return fmt.Errorf("create admin task XML: %w", err)
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err := file.Write(encodeTaskFile(xmlData)); err != nil {
		file.Close()
		return fmt.Errorf("write admin task XML: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close admin task XML: %w", err)
	}
	if _, _, err := runSchtasks(ctx, "/Create", "/TN", spec.Name, "/XML", path, "/F"); err != nil {
		return err
	}
	return nil
}

// DeleteAdminTask removes a task. A missing task is not an error.
func DeleteAdminTask(ctx context.Context, name string) error {
	if name == "" {
		return nil
	}
	_, _, err := runSchtasks(ctx, "/Delete", "/TN", name, "/F")
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, found, queryErr := queryAdminTaskXML(ctx, name); queryErr == nil && !found {
		return nil
	}
	return err
}

// RunAdminTask asks Task Scheduler to start the task with its registered
// highest-privilege token, without showing a UAC prompt to the caller.
func RunAdminTask(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("admin task name is empty")
	}
	_, _, err := runSchtasks(ctx, "/Run", "/TN", name)
	return err
}

// AdminTaskReady reports whether the named task exists and matches spec.
func AdminTaskReady(ctx context.Context, spec AdminTaskSpec) (bool, error) {
	raw, found, err := queryAdminTaskXML(ctx, spec.Name)
	if err != nil {
		return false, err
	}
	if !found {
		return false, nil
	}
	return adminTaskMatchesXML(raw, spec)
}

// DeleteLegacyAdminTask removes the fixed 1.x task when it still points at
// EcoPaste. Its once-at-midnight trigger could otherwise prompt for UAC at startup.
func DeleteLegacyAdminTask(ctx context.Context, executable string) error {
	raw, found, err := queryAdminTaskXML(ctx, LegacyAdminTaskName)
	if err != nil || !found {
		return err
	}
	task, err := parseQueriedTask(raw)
	if err != nil {
		return err
	}
	command := ""
	if len(task.Actions.execs) > 0 {
		command = task.Actions.execs[0].Command
	}
	if !legacyTaskBelongsTo(command, executable) {
		return nil
	}
	_, _, err = runSchtasks(ctx, "/Delete", "/TN", LegacyAdminTaskName, "/F")
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, stillThere, queryErr := queryAdminTaskXML(ctx, LegacyAdminTaskName); queryErr == nil && !stillThere {
			return nil
		}
		return err
	}
	return nil
}

func legacyTaskBelongsTo(command, executable string) bool {
	command = strings.TrimSpace(command)
	executable = strings.TrimSpace(executable)
	if command == "" || executable == "" {
		return false
	}
	if strings.EqualFold(filepath.Clean(command), filepath.Clean(executable)) {
		return true
	}
	return strings.EqualFold(filepath.Base(command), filepath.Base(executable))
}

// LaunchElevated starts executable with the runas verb, which shows the UAC
// consent prompt for a standard process.
func LaunchElevated(ctx context.Context, executable string, args []string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if executable == "" {
		return errors.New("executable is empty")
	}
	verb, err := win.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := win.UTF16PtrFromString(executable)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if len(args) > 0 {
		argsPtr, err = win.UTF16PtrFromString(joinArguments(args))
		if err != nil {
			return err
		}
	}
	var cwdPtr *uint16
	if dir := filepath.Dir(executable); dir != "" && dir != "." {
		if dirPtr, dirErr := win.UTF16PtrFromString(dir); dirErr == nil {
			cwdPtr = dirPtr
		}
	}
	if err := win.ShellExecute(0, verb, file, argsPtr, cwdPtr, win.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("ShellExecute runas: %w", err)
	}
	return nil
}

// LaunchStandardFromElevated starts a new instance with the current user's
// standard token. An elevated process cannot drop its token through CreateProcess,
// so Task Scheduler runs a temporary least-privilege task with a logon trigger
// omitted and the task is removed immediately after it starts.
func LaunchStandardFromElevated(ctx context.Context, executable string, args []string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	sid, err := CurrentUserSID()
	if err != nil {
		return err
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Errorf("generate standard launch task name: %w", err)
	}
	spec := AdminTaskSpec{
		Name:       "EcoPasteStandard-" + hex.EncodeToString(random[:]),
		UserSID:    sid,
		Executable: executable,
		Arguments:  joinArguments(args),
	}
	xmlData, err := buildAdminTaskXML(spec, false)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "ecopaste-standard-task-*.xml")
	if err != nil {
		return fmt.Errorf("create standard launch task XML: %w", err)
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err := file.Write(encodeTaskFile(xmlData)); err != nil {
		file.Close()
		return fmt.Errorf("write standard launch task XML: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close standard launch task XML: %w", err)
	}
	if _, _, err := runSchtasks(ctx, "/Create", "/TN", spec.Name, "/XML", path, "/F"); err != nil {
		return err
	}
	_, _, runErr := runSchtasks(ctx, "/Run", "/TN", spec.Name)
	// Delete the task even when /Run fails; a running instance is unaffected.
	_, _, _ = runSchtasks(ctx, "/Delete", "/TN", spec.Name, "/F")
	return runErr
}

func joinArguments(args []string) string {
	escaped := make([]string, len(args))
	for index, arg := range args {
		escaped[index] = win.EscapeArg(arg)
	}
	return strings.Join(escaped, " ")
}

// RemoveRunEntry removes the NSGo Run value so Windows does not start a
// standard instance at sign-in after administrator mode is enabled.
func RemoveRunEntry(appID string) error {
	if appID == "" {
		return nil
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(appID); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// WaitForProcessExit waits for pid to exit, returning whether it exited within
// timeout. Handoff launches use this so the replacement process opens data
// stores only after the old instance has closed them.
func WaitForProcessExit(pid uint32, timeout time.Duration) bool {
	if pid == 0 {
		return true
	}
	handle, err := win.OpenProcess(win.SYNCHRONIZE, false, pid)
	if err != nil {
		// The process no longer exists when OpenProcess reports an invalid parameter.
		return errors.Is(err, win.ERROR_INVALID_PARAMETER)
	}
	defer win.CloseHandle(handle)
	if timeout < 0 {
		timeout = 0
	}
	wait := uint32(timeout / time.Millisecond)
	event, err := win.WaitForSingleObject(handle, wait)
	if err != nil {
		return false
	}
	return event == win.WAIT_OBJECT_0
}

func runSchtasks(ctx context.Context, args ...string) ([]byte, []byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, schtasksTimeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, "schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return stdout.Bytes(), stderr.Bytes(), ctxErr
		}
		var message string
		if detail := strings.TrimSpace(decodeCommandOutput(stderr.Bytes())); detail != "" {
			message = detail
		} else {
			message = strings.TrimSpace(decodeCommandOutput(stdout.Bytes()))
		}
		if message != "" {
			return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("schtasks %s: %w: %s", args[0], err, message)
		}
		return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("schtasks %s: %w", args[0], err)
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}

// queryAdminTaskXML returns the task XML decoded to UTF-8. schtasks writes its
// redirected XML using the system ANSI code page on some Windows builds.
func queryAdminTaskXML(ctx context.Context, name string) ([]byte, bool, error) {
	if name == "" {
		return nil, false, nil
	}
	stdout, _, err := runSchtasks(ctx, "/Query", "/TN", name, "/XML")
	if err != nil {
		if ctx != nil && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, false, nil
		}
		return nil, false, err
	}
	decoded := decodeCommandOutput(stdout)
	decoded = strings.TrimPrefix(decoded, "\ufeff")
	decoded = strings.TrimSpace(decoded)
	if decoded == "" {
		return nil, false, errors.New("schtasks returned an empty task XML")
	}
	return []byte(decoded), true, nil
}

func decodeCommandOutput(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if len(data) >= 2 {
		switch {
		case data[0] == 0xFF && data[1] == 0xFE:
			return win.UTF16ToString(bytesToUTF16(data[2:], true))
		case data[0] == 0xFE && data[1] == 0xFF:
			return win.UTF16ToString(bytesToUTF16(data[2:], false))
		}
	}
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return string(data[3:])
	}
	if utf8.Valid(data) {
		return string(data)
	}
	return decodeANSICodePage(data)
}

func bytesToUTF16(data []byte, littleEndian bool) []uint16 {
	n := len(data) / 2
	out := make([]uint16, n)
	for i := 0; i < n; i++ {
		a, b := data[i*2], data[i*2+1]
		if littleEndian {
			out[i] = uint16(a) | uint16(b)<<8
		} else {
			out[i] = uint16(b) | uint16(a)<<8
		}
	}
	return out
}

func decodeANSICodePage(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	codePage := win.GetACP()
	size, err := win.MultiByteToWideChar(codePage, 0, &data[0], int32(len(data)), nil, 0)
	if err != nil || size == 0 {
		return string(data)
	}
	wide := make([]uint16, size)
	if _, err := win.MultiByteToWideChar(codePage, 0, &data[0], int32(len(data)), &wide[0], size); err != nil {
		return string(data)
	}
	return win.UTF16ToString(wide)
}
