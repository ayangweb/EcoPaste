//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	win "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const windowsProcessWaitTimeout = 10 * time.Second

var errWindowsStartupNotAttached = errors.New("windows startup coordination is not attached")

type windowsAdminBackend interface {
	Elevated() bool
	UserSID() (string, error)
	Executable() (string, error)
	ProcessID() uint32
	TaskReady(ctx context.Context, spec win.AdminTaskSpec) (bool, error)
	EnsureTask(ctx context.Context, spec win.AdminTaskSpec) error
	DeleteTask(ctx context.Context, name string) error
	RunTask(ctx context.Context, name string) error
	DeleteLegacyTask(ctx context.Context, executable string) error
	DeleteLegacyRunEntries(executable string) error
	LaunchElevated(ctx context.Context, executable string, args []string) error
	LaunchStandardFromElevated(ctx context.Context, executable string, args []string) error
	RemoveRunEntry(appID string) error
}

type windowsLoginItem interface {
	Apply(parent context.Context, requested func() bool, persist func() error) error
}

type nativeWindowsAdminBackend struct{}

func (nativeWindowsAdminBackend) Elevated() bool { return win.IsElevated() }

func (nativeWindowsAdminBackend) UserSID() (string, error) { return win.CurrentUserSID() }

func (nativeWindowsAdminBackend) Executable() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Clean(executable), nil
}

func (nativeWindowsAdminBackend) ProcessID() uint32 { return uint32(os.Getpid()) }

func (nativeWindowsAdminBackend) TaskReady(ctx context.Context, spec win.AdminTaskSpec) (bool, error) {
	return win.AdminTaskReady(ctx, spec)
}

func (nativeWindowsAdminBackend) EnsureTask(ctx context.Context, spec win.AdminTaskSpec) error {
	return win.EnsureAdminTask(ctx, spec)
}

func (nativeWindowsAdminBackend) DeleteTask(ctx context.Context, name string) error {
	return win.DeleteAdminTask(ctx, name)
}

func (nativeWindowsAdminBackend) RunTask(ctx context.Context, name string) error {
	return win.RunAdminTask(ctx, name)
}

func (nativeWindowsAdminBackend) DeleteLegacyTask(ctx context.Context, executable string) error {
	return win.DeleteLegacyAdminTask(ctx, executable)
}

func (nativeWindowsAdminBackend) DeleteLegacyRunEntries(executable string) error {
	return win.DeleteLegacyRunEntries(executable)
}

func (nativeWindowsAdminBackend) LaunchElevated(ctx context.Context, executable string, args []string) error {
	return win.LaunchElevated(ctx, executable, args)
}

func (nativeWindowsAdminBackend) LaunchStandardFromElevated(ctx context.Context, executable string, args []string) error {
	return win.LaunchStandardFromElevated(ctx, executable, args)
}

func (nativeWindowsAdminBackend) RemoveRunEntry(appID string) error {
	return win.RemoveRunEntry(appID)
}

type windowsStartup struct {
	mu       sync.Mutex
	statusMu sync.RWMutex

	store     *settings.Store
	appID     string
	backend   windowsAdminBackend
	login     windowsLoginItem
	ctx       context.Context
	quit      func()
	taskReady bool
}

func newWindowsStartup(store *settings.Store, appID string, backend windowsAdminBackend) *windowsStartup {
	if backend == nil {
		backend = nativeWindowsAdminBackend{}
	}
	return &windowsStartup{store: store, appID: appID, backend: backend}
}

// Attach binds the coordinator to the running app scope. It runs in onApp
// before startup synchronization starts.
func (s *windowsStartup) Attach(ctx context.Context, login windowsLoginItem, quit func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	s.ctx = ctx
	s.login = login
	s.quit = quit
}

// Status reports the cached task readiness and the live token elevation. The
// cache keeps settings loads off schtasks while the UI observer runs.
func (s *windowsStartup) Status() (runningAsAdmin, taskReady bool) {
	s.statusMu.RLock()
	taskReady = s.taskReady
	s.statusMu.RUnlock()
	return s.backend.Elevated(), taskReady
}

func (s *windowsStartup) taskSpec(executable, userSID string, logon bool) win.AdminTaskSpec {
	return win.AdminTaskSpec{
		Name:         win.AdminTaskName(s.appID, userSID),
		UserSID:      userSID,
		Executable:   executable,
		Arguments:    adminTaskArgument,
		LogonTrigger: logon,
	}
}

func (s *windowsStartup) cleanupLegacyTask(ctx context.Context, executable string) {
	// Only the release app owns the 1.x task; dev builds must not remove the
	// installed app's startup entry while testing.
	if s.appID != storage.ReleaseBundleID {
		return
	}
	if err := s.backend.DeleteLegacyTask(ctx, executable); err != nil {
		slog.Warn("delete legacy administrator task", "module", "desktopapp.startup", "error", err)
	}
}

func (s *windowsStartup) cleanupLegacyRunEntries(executable string) {
	// A 1.x Run value starts a second copy at sign-in beside the 2.x entry.
	// Only the release app owns those values; dev builds must leave the
	// installed app's login entries alone.
	if s.appID != storage.ReleaseBundleID {
		return
	}
	if err := s.backend.DeleteLegacyRunEntries(executable); err != nil {
		slog.Warn("delete legacy login entries", "module", "desktopapp.startup", "error", err)
	}
}

// Prepare runs before the database and NSGo single-instance lock are opened.
// It reconciles the task and Run key, persists a handoff-enabled setting, or
// hands off to an elevated instance. Returning exit=true closes settings and
// logger and lets the replacement process continue.
func (s *windowsStartup) Prepare(ctx context.Context, options windowsStartupOptions) (exit, showSettings bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	elevated := s.backend.Elevated()
	if options.EnableAdminFromPID != 0 && elevated {
		if _, err := s.store.Update(map[string]any{"general": map[string]any{"runAsAdmin": true}}); err != nil {
			slog.Error("persist administrator launch setting", "module", "desktopapp.startup", "error", err)
		}
	}
	general := s.store.Snapshot().General
	executable, executableErr := s.backend.Executable()
	userSID, userSIDErr := s.backend.UserSID()
	if executableErr == nil {
		s.cleanupLegacyRunEntries(executable)
	}
	if general.RunAsAdmin {
		if err := s.backend.RemoveRunEntry(s.appID); err != nil {
			slog.Warn("remove standard login entry for administrator launch", "module", "desktopapp.startup", "error", err)
		}
		switch {
		case elevated:
			if executableErr != nil || userSIDErr != nil {
				slog.Error("prepare administrator launch task", "module", "desktopapp.startup", "executable_error", executableErr, "user_error", userSIDErr)
				break
			}
			spec := s.taskSpec(executable, userSID, general.AutoStart)
			if err := s.backend.EnsureTask(ctx, spec); err != nil {
				slog.Error("ensure administrator launch task", "module", "desktopapp.startup", "error", err)
			} else {
				s.cleanupLegacyTask(ctx, executable)
			}
		case options.StandardRestartedFromPID != 0:
			// The elevated instance only lowers to a standard process after
			// persisting runAsAdmin=false. Seeing true here means that handoff
			// rolled back and the elevated instance is still running.
			slog.Warn("exit unconfirmed standard restart handoff", "module", "desktopapp.startup")
			return true, false
		case !options.AdminTaskLaunch && !options.AdminRestartLaunch:
			if s.launchAdminFromStandardLocked(ctx, executable, executableErr, userSID, userSIDErr, general.AutoStart, options) {
				return true, false
			}
		}
	} else if elevated && userSIDErr == nil {
		if err := s.backend.DeleteTask(ctx, win.AdminTaskName(s.appID, userSID)); err != nil {
			slog.Warn("delete unused administrator task", "module", "desktopapp.startup", "error", err)
		}
		if executableErr == nil {
			s.cleanupLegacyTask(ctx, executable)
		}
	}
	s.refreshStatusLocked(ctx)
	return false, options.ShowSettings
}

func (s *windowsStartup) launchAdminFromStandardLocked(
	ctx context.Context,
	executable string,
	executableErr error,
	userSID string,
	userSIDErr error,
	autoStart bool,
	options windowsStartupOptions,
) bool {
	if executableErr == nil && userSIDErr == nil {
		spec := s.taskSpec(executable, userSID, autoStart)
		ready, err := s.backend.TaskReady(ctx, spec)
		if err != nil {
			slog.Warn("check administrator launch task at startup", "module", "desktopapp.startup", "error", err)
		} else if ready {
			if options.LoginLaunch {
				// The logon trigger already starts the elevated task at sign-in.
				// A standard copy from a stale Run entry must exit instead of
				// starting a second elevated instance, which would reopen settings.
				return true
			}
			if err := s.backend.RunTask(ctx, spec.Name); err == nil {
				return true
			} else {
				slog.Warn("run administrator launch task at startup", "module", "desktopapp.startup", "error", err)
			}
		}
	}
	if options.LoginLaunch {
		// A standard copy started by a stale Run key at sign-in must never fall
		// back to ShellExecute "runas", which would show a UAC prompt at login.
		slog.Info("skip administrator prompt for login launch", "module", "desktopapp.startup")
		return false
	}
	if executableErr != nil {
		return false
	}
	args := []string{adminRestartArgument}
	if options.ShowSettings {
		args = append(args, showSettingsArgument)
	}
	if err := s.backend.LaunchElevated(ctx, executable, args); err != nil {
		slog.Warn("request administrator handoff", "module", "desktopapp.startup", "error", err)
		return false
	}
	return true
}

func (s *windowsStartup) refreshStatusLocked(ctx context.Context) {
	general := s.store.Snapshot().General
	ready := false
	if general.RunAsAdmin {
		executable, executableErr := s.backend.Executable()
		userSID, userSIDErr := s.backend.UserSID()
		if executableErr == nil && userSIDErr == nil {
			ok, err := s.backend.TaskReady(ctx, s.taskSpec(executable, userSID, general.AutoStart))
			if err != nil {
				slog.Warn("read administrator launch task status", "module", "desktopapp.startup", "error", err)
			} else {
				ready = ok
			}
		}
	}
	s.statusMu.Lock()
	s.taskReady = ready
	s.statusMu.Unlock()
}

func (s *windowsStartup) contextOrBackground() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// SyncStored aligns the scheduled task and standard login item with the stored
// general.autoStart and general.runAsAdmin settings. It is used at startup and
// after a backup import replaces the settings.
func (s *windowsStartup) SyncStored(ctx context.Context, store *settings.Store) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login == nil {
		return errWindowsStartupNotAttached
	}
	return s.syncStoredLocked(ctx, store)
}

func (s *windowsStartup) SyncAsync(store *settings.Store) {
	go func() {
		if err := s.SyncStored(context.Background(), store); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("sync Windows startup configuration", "module", "desktopapp.startup", "error", err)
		}
	}()
}

func (s *windowsStartup) syncStoredLocked(ctx context.Context, store *settings.Store) error {
	general := store.Snapshot().General
	var firstErr error
	recordErr := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	elevated := s.backend.Elevated()
	executable, executableErr := s.backend.Executable()
	userSID, userSIDErr := s.backend.UserSID()
	if general.RunAsAdmin {
		if err := s.backend.RemoveRunEntry(s.appID); err != nil {
			slog.Warn("remove Run entry for administrator launch", "module", "desktopapp.startup", "error", err)
		}
		if err := s.login.Apply(ctx, func() bool { return false }, nil); err != nil {
			slog.Error("disable standard login item for administrator launch", "module", "desktopapp.startup", "error", err)
			recordErr(err)
		}
		if elevated {
			switch {
			case executableErr != nil:
				recordErr(fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), executableErr))
			case userSIDErr != nil:
				recordErr(fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), userSIDErr))
			default:
				spec := s.taskSpec(executable, userSID, general.AutoStart)
				if err := s.backend.EnsureTask(ctx, spec); err != nil {
					slog.Error("ensure administrator launch task", "module", "desktopapp.startup", "error", err)
					recordErr(fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err))
				} else {
					s.cleanupLegacyTask(ctx, executable)
				}
			}
		} else {
			ready := false
			if executableErr == nil && userSIDErr == nil {
				ok, err := s.backend.TaskReady(ctx, s.taskSpec(executable, userSID, general.AutoStart))
				if err != nil {
					slog.Warn("check administrator launch task", "module", "desktopapp.startup", "error", err)
				} else {
					ready = ok
				}
			}
			if !ready {
				recordErr(i18n.Error(i18n.AdminSyncRequiresAdmin))
			}
		}
	} else {
		if elevated {
			if userSIDErr != nil {
				recordErr(fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), userSIDErr))
			} else if err := s.backend.DeleteTask(ctx, win.AdminTaskName(s.appID, userSID)); err != nil {
				slog.Error("delete unused administrator task", "module", "desktopapp.startup", "error", err)
				recordErr(fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err))
			}
			if executableErr == nil {
				s.cleanupLegacyTask(ctx, executable)
			}
		}
		if err := s.login.Apply(ctx, func() bool { return general.AutoStart }, nil); err != nil {
			slog.Error("sync login item", "module", "desktopapp.startup", "error", err)
			recordErr(err)
		}
	}
	s.refreshStatusLocked(ctx)
	return firstErr
}

// ApplyAutoStart updates general.autoStart. In administrator mode the logon
// trigger lives on the elevated task, so the standard Run key stays disabled.
func (s *windowsStartup) ApplyAutoStart(enabled bool, persist func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login == nil {
		return errWindowsStartupNotAttached
	}
	ctx := s.contextOrBackground()
	general := s.store.Snapshot().General
	if !general.RunAsAdmin {
		if err := s.login.Apply(ctx, func() bool { return enabled }, persist); err != nil {
			return err
		}
		s.refreshStatusLocked(ctx)
		return nil
	}
	if !s.backend.Elevated() {
		return i18n.Error(i18n.AdminAutoStartNeedsAdmin)
	}
	executable, err := s.backend.Executable()
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	userSID, err := s.backend.UserSID()
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	spec := s.taskSpec(executable, userSID, enabled)
	if err := s.backend.EnsureTask(ctx, spec); err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	restoreTask := func() {
		if err := s.backend.EnsureTask(ctx, s.taskSpec(executable, userSID, general.AutoStart)); err != nil {
			slog.Error("restore administrator task after failed autostart update", "module", "desktopapp.startup", "error", err)
		}
	}
	if err := s.login.Apply(ctx, func() bool { return false }, nil); err != nil {
		restoreTask()
		return err
	}
	if persist != nil {
		if err := persist(); err != nil {
			restoreTask()
			return err
		}
	}
	s.cleanupLegacyTask(ctx, executable)
	s.refreshStatusLocked(ctx)
	return nil
}

// ApplyRunAsAdmin switches administrator launch on or off. A standard -> admin
// change relaunches through UAC once; the new elevated process persists the
// setting and creates the task. An admin -> standard change launches a
// standard instance through a temporary least-privilege task, then lowers the
// stored setting before the old process exits.
func (s *windowsStartup) ApplyRunAsAdmin(enabled bool, persist func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login == nil {
		return errWindowsStartupNotAttached
	}
	ctx := s.contextOrBackground()
	general := s.store.Snapshot().General
	if general.RunAsAdmin == enabled {
		if persist != nil {
			if err := persist(); err != nil {
				return err
			}
		}
		s.refreshStatusLocked(ctx)
		return nil
	}
	elevated := s.backend.Elevated()
	if enabled {
		if !elevated {
			executable, err := s.backend.Executable()
			if err != nil {
				return i18n.Error(i18n.AdminElevationFailed)
			}
			args := []string{
				fmt.Sprintf("%s%d", enableAdminArgPrefix, s.backend.ProcessID()),
				showSettingsArgument,
			}
			if err := s.backend.LaunchElevated(ctx, executable, args); err != nil {
				slog.Error("request administrator restart", "module", "desktopapp.startup", "error", err)
				return i18n.Error(i18n.AdminElevationFailed)
			}
			s.requestQuitLocked()
			return nil
		}
		return s.enableAdminElevatedLocked(ctx, general.AutoStart, persist)
	}
	return s.disableAdminLocked(ctx, elevated, general.AutoStart, persist)
}

func (s *windowsStartup) enableAdminElevatedLocked(ctx context.Context, autoStart bool, persist func() error) error {
	executable, err := s.backend.Executable()
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	userSID, err := s.backend.UserSID()
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	spec := s.taskSpec(executable, userSID, autoStart)
	if err := s.backend.EnsureTask(ctx, spec); err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	if err := s.login.Apply(ctx, func() bool { return false }, nil); err != nil {
		_ = s.backend.DeleteTask(ctx, spec.Name)
		return err
	}
	if persist != nil {
		if err := persist(); err != nil {
			_ = s.backend.DeleteTask(ctx, spec.Name)
			if autoStart {
				if restoreErr := s.login.Apply(ctx, func() bool { return true }, nil); restoreErr != nil {
					slog.Warn("restore standard login item after failed administrator enable", "module", "desktopapp.startup", "error", restoreErr)
				}
			}
			return err
		}
	}
	s.cleanupLegacyTask(ctx, executable)
	s.refreshStatusLocked(ctx)
	return nil
}

func (s *windowsStartup) disableAdminLocked(ctx context.Context, elevated, autoStart bool, persist func() error) error {
	executable, executableErr := s.backend.Executable()
	userSID, userSIDErr := s.backend.UserSID()
	if !elevated {
		if userSIDErr == nil {
			if err := s.backend.DeleteTask(ctx, win.AdminTaskName(s.appID, userSID)); err != nil {
				slog.Warn("delete administrator task", "module", "desktopapp.startup", "error", err)
			}
		}
		if executableErr == nil {
			s.cleanupLegacyTask(ctx, executable)
		}
		if err := s.login.Apply(ctx, func() bool { return autoStart }, nil); err != nil {
			return err
		}
		if persist != nil {
			if err := persist(); err != nil {
				return err
			}
		}
		s.refreshStatusLocked(ctx)
		return nil
	}
	if executableErr != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), executableErr)
	}
	if userSIDErr != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), userSIDErr)
	}
	taskName := win.AdminTaskName(s.appID, userSID)
	args := []string{
		fmt.Sprintf("%s%d", standardRestartArgPrefix, s.backend.ProcessID()),
		showSettingsArgument,
	}
	if err := s.backend.LaunchStandardFromElevated(ctx, executable, args); err != nil {
		slog.Error("launch standard permission handoff", "module", "desktopapp.startup", "error", err)
		return fmt.Errorf(i18n.T(i18n.AdminStandardRestartFailed), err)
	}
	if err := s.backend.DeleteTask(ctx, taskName); err != nil {
		return fmt.Errorf(i18n.T(i18n.AdminTaskSyncFailed), err)
	}
	restoreAdminTask := func() {
		if err := s.backend.EnsureTask(ctx, s.taskSpec(executable, userSID, autoStart)); err != nil {
			slog.Error("restore administrator task after failed handoff", "module", "desktopapp.startup", "error", err)
		}
	}
	if err := s.login.Apply(ctx, func() bool { return autoStart }, nil); err != nil {
		restoreAdminTask()
		return err
	}
	if persist != nil {
		if err := persist(); err != nil {
			restoreAdminTask()
			_ = s.login.Apply(ctx, func() bool { return false }, nil)
			return err
		}
	}
	s.cleanupLegacyTask(ctx, executable)
	s.refreshStatusLocked(ctx)
	s.requestQuitLocked()
	return nil
}

func (s *windowsStartup) requestQuitLocked() {
	if s.quit != nil {
		s.quit()
	}
}
