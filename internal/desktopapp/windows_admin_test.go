//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	win "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

type adminLaunchCall struct {
	executable string
	args       []string
}

type fakeAdminBackend struct {
	elevated bool
	sid      string
	exe      string
	pid      uint32

	taskReady           bool
	taskSpec            *win.AdminTaskSpec
	runCalls            []string
	ensureCalls         []win.AdminTaskSpec
	deleteCalls         []string
	legacyCalls         []string
	legacyRunCalls      []string
	launchElevatedCalls []adminLaunchCall
	launchStandardCalls []adminLaunchCall
	removeRunCalls      []string

	taskQueryErr      error
	ensureErr         error
	deleteErr         error
	runErr            error
	legacyErr         error
	launchElevatedErr error
	launchStandardErr error
	removeRunErr      error
}

func (f *fakeAdminBackend) Elevated() bool { return f.elevated }

func (f *fakeAdminBackend) UserSID() (string, error) {
	if f.sid == "" {
		return "", errors.New("no sid")
	}
	return f.sid, nil
}

func (f *fakeAdminBackend) Executable() (string, error) {
	if f.exe == "" {
		return "", errors.New("no executable")
	}
	return f.exe, nil
}

func (f *fakeAdminBackend) ProcessID() uint32 { return f.pid }

func (f *fakeAdminBackend) TaskReady(ctx context.Context, spec win.AdminTaskSpec) (bool, error) {
	if f.taskQueryErr != nil {
		return false, f.taskQueryErr
	}
	return f.taskReady, nil
}

func (f *fakeAdminBackend) EnsureTask(ctx context.Context, spec win.AdminTaskSpec) error {
	f.ensureCalls = append(f.ensureCalls, spec)
	if f.ensureErr != nil {
		return f.ensureErr
	}
	copied := spec
	f.taskSpec = &copied
	f.taskReady = true
	return nil
}

func (f *fakeAdminBackend) DeleteTask(ctx context.Context, name string) error {
	f.deleteCalls = append(f.deleteCalls, name)
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.taskSpec = nil
	f.taskReady = false
	return nil
}

func (f *fakeAdminBackend) RunTask(ctx context.Context, name string) error {
	f.runCalls = append(f.runCalls, name)
	return f.runErr
}

func (f *fakeAdminBackend) DeleteLegacyTask(ctx context.Context, executable string) error {
	f.legacyCalls = append(f.legacyCalls, executable)
	return f.legacyErr
}

func (f *fakeAdminBackend) DeleteLegacyRunEntries(executable string) error {
	f.legacyRunCalls = append(f.legacyRunCalls, executable)
	return f.legacyErr
}

func (f *fakeAdminBackend) LaunchElevated(ctx context.Context, executable string, args []string) error {
	f.launchElevatedCalls = append(f.launchElevatedCalls, adminLaunchCall{executable: executable, args: append([]string(nil), args...)})
	return f.launchElevatedErr
}

func (f *fakeAdminBackend) LaunchStandardFromElevated(ctx context.Context, executable string, args []string) error {
	f.launchStandardCalls = append(f.launchStandardCalls, adminLaunchCall{executable: executable, args: append([]string(nil), args...)})
	return f.launchStandardErr
}

func (f *fakeAdminBackend) RemoveRunEntry(appID string) error {
	f.removeRunCalls = append(f.removeRunCalls, appID)
	return f.removeRunErr
}

type fakeLoginItem struct {
	enabled bool
	calls   []bool
	err     error
}

func (f *fakeLoginItem) Apply(ctx context.Context, requested func() bool, persist func() error) error {
	desired := requested()
	f.calls = append(f.calls, desired)
	if f.err != nil {
		return f.err
	}
	f.enabled = desired
	if persist != nil {
		return persist()
	}
	return nil
}

func newAdminTestStore(t *testing.T, general settings.General) *settings.Store {
	t.Helper()
	store, err := settings.Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatalf("settings.Open: %v", err)
	}
	if _, err := store.Update(map[string]any{"general": map[string]any{
		"autoStart":  general.AutoStart,
		"runAsAdmin": general.RunAsAdmin,
	}}); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	return store
}

func newTestWindowsStartup(store *settings.Store, backend *fakeAdminBackend) (*windowsStartup, *fakeLoginItem, *int) {
	login := &fakeLoginItem{}
	quitCalls := 0
	startup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", backend)
	startup.Attach(context.Background(), login, func() { quitCalls++ })
	return startup, login, &quitCalls
}

func persistGeneralRunAsAdmin(store *settings.Store, value bool) func() error {
	return func() error {
		_, err := store.Update(map[string]any{"general": map[string]any{"runAsAdmin": value}})
		return err
	}
}

func TestParseWindowsStartupArgs(t *testing.T) {
	options := parseWindowsStartupArgs([]string{
		`C:\Apps\EcoPaste.exe`,
		"--ecopaste-enable-admin=42",
		"--ecopaste-show-settings",
		"--nsgo-launched-at-login",
		"--ecopaste-admin-task",
		"--ecopaste-admin-restart",
	})
	if options.EnableAdminFromPID != 42 || options.StandardRestartedFromPID != 0 ||
		!options.ShowSettings || !options.LoginLaunch || !options.AdminTaskLaunch || !options.AdminRestartLaunch {
		t.Fatalf("options = %+v", options)
	}
	legacy := parseWindowsStartupArgs([]string{`C:\Apps\EcoPaste.exe`, "--auto-launch"})
	if !legacy.LoginLaunch || legacy.ShowSettings {
		t.Fatalf("legacy launch options = %+v, want login launch", legacy)
	}
	if !parseWindowsStartupArgs([]string{"-auto-launch"}).LoginLaunch {
		t.Fatal("single-dash legacy launch should count as login launch")
	}
	if pid := options.waitPID(); pid != 42 {
		t.Fatalf("waitPID = %d, want 42", pid)
	}
	standard := parseWindowsStartupArgs([]string{"--ecopaste-standard-restarted=77", "--ecopaste-enable-admin=bad"})
	if standard.EnableAdminFromPID != 0 || standard.StandardRestartedFromPID != 77 || standard.waitPID() != 77 {
		t.Fatalf("standard options = %+v", standard)
	}
	if empty := parseWindowsStartupArgs([]string{"file.ecopastebak", "--ecopaste-enable-admin=0"}); empty.waitPID() != 0 || empty.ShowSettings {
		t.Fatalf("empty options = %+v", empty)
	}
}

func TestPrepareHandsOffStandardToAdmin(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	backend := &fakeAdminBackend{
		sid:       "S-1-5-21-1",
		exe:       `C:\Apps\EcoPaste.exe`,
		pid:       100,
		taskReady: true,
	}
	startup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", backend)
	exit, show := startup.Prepare(context.Background(), windowsStartupOptions{})
	if !exit || show {
		t.Fatalf("Prepare exit=%v show=%v, want true/false", exit, show)
	}
	wantName := win.AdminTaskName("com.ayangweb.eco-paste.dev", backend.sid)
	if !reflect.DeepEqual(backend.runCalls, []string{wantName}) {
		t.Fatalf("runCalls = %v, want [%s]", backend.runCalls, wantName)
	}
	if len(backend.launchElevatedCalls) != 0 {
		t.Fatalf("launchElevatedCalls = %+v, want none when task ran", backend.launchElevatedCalls)
	}
	if !reflect.DeepEqual(backend.removeRunCalls, []string{"com.ayangweb.eco-paste.dev"}) {
		t.Fatalf("removeRunCalls = %v", backend.removeRunCalls)
	}
}

func TestPrepareStandardRestartHandoffDoesNotElevateOnRollback(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	backend := &fakeAdminBackend{
		sid:       "S-1-5-21-1",
		exe:       `C:\Apps\EcoPaste.exe`,
		pid:       100,
		taskReady: true,
	}
	startup, _, _ := newTestWindowsStartup(store, backend)
	exit, show := startup.Prepare(context.Background(), windowsStartupOptions{
		StandardRestartedFromPID: 55,
		ShowSettings:             true,
	})
	if !exit || show {
		t.Fatalf("Prepare exit=%v show=%v, want true/false", exit, show)
	}
	if len(backend.runCalls) != 0 || len(backend.launchElevatedCalls) != 0 {
		t.Fatalf("rolled-back handoff should exit quietly: runs=%v launches=%+v", backend.runCalls, backend.launchElevatedCalls)
	}

	standardStore := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: true})
	standardBackend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	standardStartup, _, _ := newTestWindowsStartup(standardStore, standardBackend)
	exit, show = standardStartup.Prepare(context.Background(), windowsStartupOptions{
		StandardRestartedFromPID: 55,
		ShowSettings:             true,
	})
	if exit || !show {
		t.Fatalf("confirmed handoff Prepare exit=%v show=%v, want false/true", exit, show)
	}
	if len(standardBackend.launchElevatedCalls) != 0 {
		t.Fatalf("standard handoff should not elevate again: %+v", standardBackend.launchElevatedCalls)
	}
}

func TestPrepareFallsBackToRunAsAndGuardsLoops(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: false})
	backend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, pid: 100}
	startup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", backend)
	exit, show := startup.Prepare(context.Background(), windowsStartupOptions{ShowSettings: true})
	if !exit || show {
		t.Fatalf("Prepare exit=%v show=%v, want true/false", exit, show)
	}
	want := []adminLaunchCall{{executable: backend.exe, args: []string{adminRestartArgument, showSettingsArgument}}}
	if !reflect.DeepEqual(backend.launchElevatedCalls, want) {
		t.Fatalf("launchElevatedCalls = %+v, want %+v", backend.launchElevatedCalls, want)
	}

	// A login launch with a missing task must never fall back to a UAC prompt.
	loginBackend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	loginStartup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", loginBackend)
	exit, _ = loginStartup.Prepare(context.Background(), windowsStartupOptions{LoginLaunch: true})
	if exit || len(loginBackend.runCalls) != 0 || len(loginBackend.launchElevatedCalls) != 0 {
		t.Fatalf("login fallback: exit=%v runs=%v launches=%+v", exit, loginBackend.runCalls, loginBackend.launchElevatedCalls)
	}

	// A login copy must leave a ready administrator task to its logon trigger
	// instead of starting a second elevated instance that reopens settings.
	readyStore := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	readyBackend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, taskReady: true}
	readyStartup := newWindowsStartup(readyStore, "com.ayangweb.eco-paste.dev", readyBackend)
	exit, show = readyStartup.Prepare(context.Background(), windowsStartupOptions{LoginLaunch: true})
	if !exit || show || len(readyBackend.runCalls) != 0 || len(readyBackend.launchElevatedCalls) != 0 {
		t.Fatalf("login task handoff: exit=%v show=%v runs=%v launches=%+v", exit, show, readyBackend.runCalls, readyBackend.launchElevatedCalls)
	}

	// A process that already came from an admin marker must not re-prompt forever.
	loopBackend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	loopStartup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", loopBackend)
	exit, _ = loopStartup.Prepare(context.Background(), windowsStartupOptions{AdminRestartLaunch: true})
	if exit || len(loopBackend.runCalls) != 0 || len(loopBackend.launchElevatedCalls) != 0 {
		t.Fatalf("loop guard: exit=%v runs=%v launches=%+v", exit, loopBackend.runCalls, loopBackend.launchElevatedCalls)
	}
}

// A release build removes old fixed-name login entries even without admin mode.
func TestPrepareCleansLegacyRunEntriesForReleaseOnly(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: true})
	releaseBackend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	releaseStartup := newWindowsStartup(store, storage.ReleaseBundleID, releaseBackend)
	exit, show := releaseStartup.Prepare(context.Background(), windowsStartupOptions{LoginLaunch: true})
	if exit || show {
		t.Fatalf("release standard Prepare exit=%v show=%v, want false/false", exit, show)
	}
	if !reflect.DeepEqual(releaseBackend.legacyRunCalls, []string{releaseBackend.exe}) {
		t.Fatalf("release legacyRunCalls = %v, want [%s]", releaseBackend.legacyRunCalls, releaseBackend.exe)
	}

	devBackend := &fakeAdminBackend{sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	devStartup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", devBackend)
	devStartup.Prepare(context.Background(), windowsStartupOptions{})
	if len(devBackend.legacyRunCalls) != 0 {
		t.Fatalf("dev legacyRunCalls = %v, want none", devBackend.legacyRunCalls)
	}
}

func TestPrepareElevatedAdminEnsuresTaskAndCleansStandardState(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	startup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", backend)
	exit, _ := startup.Prepare(context.Background(), windowsStartupOptions{})
	if exit {
		t.Fatal("elevated admin process should not exit")
	}
	if len(backend.ensureCalls) != 1 || !backend.ensureCalls[0].LogonTrigger || backend.ensureCalls[0].Arguments != adminTaskArgument {
		t.Fatalf("ensureCalls = %+v", backend.ensureCalls)
	}
	if !reflect.DeepEqual(backend.removeRunCalls, []string{"com.ayangweb.eco-paste.dev"}) {
		t.Fatalf("removeRunCalls = %v", backend.removeRunCalls)
	}
	if len(backend.legacyCalls) != 0 || len(backend.legacyRunCalls) != 0 {
		t.Fatalf("dev build should not remove the installed app's legacy startup entries: tasks=%v runs=%v", backend.legacyCalls, backend.legacyRunCalls)
	}
	running, ready := startup.Status()
	if !running || !ready {
		t.Fatalf("Status = %v/%v, want true/true", running, ready)
	}

	// A release build removes the fixed 1.x task after creating its own task.
	prodStore := newAdminTestStore(t, settings.General{RunAsAdmin: true})
	prodBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	prodStartup := newWindowsStartup(prodStore, storage.ReleaseBundleID, prodBackend)
	prodStartup.Prepare(context.Background(), windowsStartupOptions{})
	if !reflect.DeepEqual(prodBackend.legacyCalls, []string{prodBackend.exe}) {
		t.Fatalf("release legacyCalls = %v, want [%s]", prodBackend.legacyCalls, prodBackend.exe)
	}
	if !reflect.DeepEqual(prodBackend.legacyRunCalls, []string{prodBackend.exe}) {
		t.Fatalf("release legacyRunCalls = %v, want [%s]", prodBackend.legacyRunCalls, prodBackend.exe)
	}

	// A manual elevated launch with the setting off removes stale admin tasks.
	offStore := newAdminTestStore(t, settings.General{RunAsAdmin: false})
	offBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, taskReady: true}
	offStartup := newWindowsStartup(offStore, "com.ayangweb.eco-paste.dev", offBackend)
	offStartup.Prepare(context.Background(), windowsStartupOptions{})
	wantName := win.AdminTaskName("com.ayangweb.eco-paste.dev", offBackend.sid)
	if !reflect.DeepEqual(offBackend.deleteCalls, []string{wantName}) {
		t.Fatalf("deleteCalls = %v, want [%s]", offBackend.deleteCalls, wantName)
	}
}

func TestPrepareEnableAdminHandoffPersistsOnlyWhenElevated(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: false})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	startup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", backend)
	exit, _ := startup.Prepare(context.Background(), windowsStartupOptions{EnableAdminFromPID: 123})
	if exit {
		t.Fatal("elevated enable handoff should continue into app")
	}
	if !store.Snapshot().General.RunAsAdmin {
		t.Fatal("elevated enable handoff should persist runAsAdmin=true")
	}
	if len(backend.ensureCalls) != 1 || backend.ensureCalls[0].LogonTrigger {
		t.Fatalf("ensureCalls = %+v, want demand-only task", backend.ensureCalls)
	}

	standardStore := newAdminTestStore(t, settings.General{RunAsAdmin: false})
	standardBackend := &fakeAdminBackend{elevated: false, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	standardStartup := newWindowsStartup(standardStore, "com.ayangweb.eco-paste.dev", standardBackend)
	standardStartup.Prepare(context.Background(), windowsStartupOptions{EnableAdminFromPID: 123})
	if standardStore.Snapshot().General.RunAsAdmin {
		t.Fatal("standard process must not persist runAsAdmin=true")
	}
}

func TestPrepareEnableAdminHandoffShowsSettingsOnRestart(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: false})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	startup := newWindowsStartup(store, "com.ayangweb.eco-paste.dev", backend)
	exit, show := startup.Prepare(context.Background(), windowsStartupOptions{EnableAdminFromPID: 123, ShowSettings: true})
	if exit || !show {
		t.Fatalf("Prepare exit=%v show=%v, want false/true", exit, show)
	}
}

func TestApplyRunAsAdminFromStandardRequestsElevation(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: true})
	backend := &fakeAdminBackend{elevated: false, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, pid: 456}
	startup, login, quitCalls := newTestWindowsStartup(store, backend)
	persistCalled := false
	err := startup.ApplyRunAsAdmin(true, func() error {
		persistCalled = true
		return nil
	})
	if err != nil {
		t.Fatalf("ApplyRunAsAdmin: %v", err)
	}
	if persistCalled {
		t.Fatal("standard process must wait for the elevated process to persist the setting")
	}
	if *quitCalls != 1 {
		t.Fatalf("quit calls = %d, want 1", *quitCalls)
	}
	if store.Snapshot().General.RunAsAdmin {
		t.Fatal("store should stay false until the elevated instance persists it")
	}
	want := []adminLaunchCall{{executable: backend.exe, args: []string{"--ecopaste-enable-admin=456", showSettingsArgument}}}
	if !reflect.DeepEqual(backend.launchElevatedCalls, want) {
		t.Fatalf("launchElevatedCalls = %+v, want %+v", backend.launchElevatedCalls, want)
	}
	if len(login.calls) != 0 {
		t.Fatalf("login calls = %v, want none before elevation", login.calls)
	}

	cancelErr := errors.New("UAC cancelled")
	backend.launchElevatedErr = cancelErr
	*quitCalls = 0
	err = startup.ApplyRunAsAdmin(true, func() error { return nil })
	if err == nil || err.Error() != i18n.T(i18n.AdminElevationFailed) {
		t.Fatalf("cancel error = %v, want localized elevation error", err)
	}
	if *quitCalls != 0 {
		t.Fatalf("quit calls after failed elevation = %d, want 0", *quitCalls)
	}
}

func TestApplyRunAsAdminElevatedEnablesAndRollsBack(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: true})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, pid: 456}
	startup, login, quitCalls := newTestWindowsStartup(store, backend)
	login.enabled = true
	err := startup.ApplyRunAsAdmin(true, persistGeneralRunAsAdmin(store, true))
	if err != nil {
		t.Fatalf("ApplyRunAsAdmin: %v", err)
	}
	if !store.Snapshot().General.RunAsAdmin {
		t.Fatal("elevated enable should persist runAsAdmin=true")
	}
	if len(backend.ensureCalls) != 1 || !backend.ensureCalls[0].LogonTrigger || backend.ensureCalls[0].Arguments != adminTaskArgument {
		t.Fatalf("ensureCalls = %+v", backend.ensureCalls)
	}
	if len(login.calls) != 1 || login.calls[0] || login.enabled {
		t.Fatalf("login calls = %v enabled=%v, want forced off", login.calls, login.enabled)
	}
	if *quitCalls != 0 {
		t.Fatalf("quit calls = %d, want 0 when already elevated", *quitCalls)
	}
	if running, ready := startup.Status(); !running || !ready {
		t.Fatalf("Status = %v/%v, want true/true", running, ready)
	}

	// Task creation failure keeps the setting off.
	failStore := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: false})
	failBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, ensureErr: errors.New("denied")}
	failStartup, failLogin, failQuit := newTestWindowsStartup(failStore, failBackend)
	if err := failStartup.ApplyRunAsAdmin(true, persistGeneralRunAsAdmin(failStore, true)); err == nil {
		t.Fatal("task failure should return an error")
	}
	if failStore.Snapshot().General.RunAsAdmin || len(failLogin.calls) != 0 || *failQuit != 0 {
		t.Fatalf("failed enable mutated state: store=%v login=%v quit=%d", failStore.Snapshot().General, failLogin.calls, *failQuit)
	}

	// Disabling the standard login item failure removes the newly created task.
	loginErrStore := newAdminTestStore(t, settings.General{RunAsAdmin: false})
	loginErrBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	loginErrStartup, loginErrLogin, loginErrQuit := newTestWindowsStartup(loginErrStore, loginErrBackend)
	loginErrLogin.err = i18n.Error(i18n.AutostartNotDisabled)
	if err := loginErrStartup.ApplyRunAsAdmin(true, persistGeneralRunAsAdmin(loginErrStore, true)); err == nil {
		t.Fatal("login item failure should abort enabling")
	}
	if loginErrStore.Snapshot().General.RunAsAdmin || len(loginErrBackend.deleteCalls) != 1 || *loginErrQuit != 0 {
		t.Fatalf("login failure cleanup: store=%v deletes=%v quit=%d", loginErrStore.Snapshot().General, loginErrBackend.deleteCalls, *loginErrQuit)
	}
}

func TestApplyRunAsAdminElevatedDisablesAndHandsOff(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, pid: 789, taskReady: true}
	startup, login, quitCalls := newTestWindowsStartup(store, backend)
	err := startup.ApplyRunAsAdmin(false, persistGeneralRunAsAdmin(store, false))
	if err != nil {
		t.Fatalf("ApplyRunAsAdmin: %v", err)
	}
	want := []adminLaunchCall{{executable: backend.exe, args: []string{"--ecopaste-standard-restarted=789", showSettingsArgument}}}
	if !reflect.DeepEqual(backend.launchStandardCalls, want) {
		t.Fatalf("launchStandardCalls = %+v, want %+v", backend.launchStandardCalls, want)
	}
	wantName := win.AdminTaskName("com.ayangweb.eco-paste.dev", backend.sid)
	if !reflect.DeepEqual(backend.deleteCalls, []string{wantName}) {
		t.Fatalf("deleteCalls = %v, want [%s]", backend.deleteCalls, wantName)
	}
	if len(login.calls) != 1 || !login.calls[0] || !login.enabled {
		t.Fatalf("login calls = %v enabled=%v, want standard login restored", login.calls, login.enabled)
	}
	if store.Snapshot().General.RunAsAdmin {
		t.Fatal("disable should persist runAsAdmin=false")
	}
	if *quitCalls != 1 {
		t.Fatalf("quit calls = %d, want 1", *quitCalls)
	}
	if running, ready := startup.Status(); !running || ready {
		t.Fatalf("Status = %v/%v, want true/false before old process exits", running, ready)
	}

	// A failed standard launch leaves admin mode untouched.
	failStore := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: false})
	failBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, pid: 789, launchStandardErr: errors.New("task run failed")}
	failStartup, failLogin, failQuit := newTestWindowsStartup(failStore, failBackend)
	if err := failStartup.ApplyRunAsAdmin(false, persistGeneralRunAsAdmin(failStore, false)); err == nil {
		t.Fatal("launch failure should return an error")
	}
	if !failStore.Snapshot().General.RunAsAdmin || len(failBackend.deleteCalls) != 0 || len(failLogin.calls) != 0 || *failQuit != 0 {
		t.Fatalf("failed disable mutated state: store=%v deletes=%v login=%v quit=%d", failStore.Snapshot().General, failBackend.deleteCalls, failLogin.calls, *failQuit)
	}

	// If login item restore fails after deleting the task, recreate the task.
	loginErrStore := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	loginErrBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, pid: 789, taskReady: true}
	loginErrStartup, loginErrLogin, loginErrQuit := newTestWindowsStartup(loginErrStore, loginErrBackend)
	loginErrLogin.err = i18n.Error(i18n.AutostartEnableFailed)
	if err := loginErrStartup.ApplyRunAsAdmin(false, persistGeneralRunAsAdmin(loginErrStore, false)); err == nil {
		t.Fatal("login failure should return an error")
	}
	if !loginErrStore.Snapshot().General.RunAsAdmin || len(loginErrBackend.ensureCalls) == 0 || *loginErrQuit != 0 {
		t.Fatalf("login rollback: store=%v ensures=%v quit=%d", loginErrStore.Snapshot().General, loginErrBackend.ensureCalls, *loginErrQuit)
	}
}

func TestApplyRunAsAdminDisableFromStandardCleansUp(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	backend := &fakeAdminBackend{elevated: false, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, taskReady: true}
	startup, login, quitCalls := newTestWindowsStartup(store, backend)
	if err := startup.ApplyRunAsAdmin(false, persistGeneralRunAsAdmin(store, false)); err != nil {
		t.Fatalf("ApplyRunAsAdmin: %v", err)
	}
	wantName := win.AdminTaskName("com.ayangweb.eco-paste.dev", backend.sid)
	if !reflect.DeepEqual(backend.deleteCalls, []string{wantName}) {
		t.Fatalf("deleteCalls = %v, want [%s]", backend.deleteCalls, wantName)
	}
	if len(login.calls) != 1 || !login.calls[0] {
		t.Fatalf("login calls = %v, want standard login restored", login.calls)
	}
	if store.Snapshot().General.RunAsAdmin || *quitCalls != 0 {
		t.Fatalf("standard disable: store=%v quit=%d", store.Snapshot().General, *quitCalls)
	}
}

func TestApplyAutoStartCoordinatesTaskAndLoginItem(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: false})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	startup, login, _ := newTestWindowsStartup(store, backend)
	login.enabled = true
	persist := func() error {
		_, err := store.Update(map[string]any{"general": map[string]any{"autoStart": true}})
		return err
	}
	if err := startup.ApplyAutoStart(true, persist); err != nil {
		t.Fatalf("ApplyAutoStart: %v", err)
	}
	if len(backend.ensureCalls) != 1 || !backend.ensureCalls[0].LogonTrigger {
		t.Fatalf("ensureCalls = %+v, want logon trigger", backend.ensureCalls)
	}
	if len(login.calls) != 1 || login.calls[0] || login.enabled {
		t.Fatalf("login calls = %v enabled=%v, want forced off", login.calls, login.enabled)
	}
	if !store.Snapshot().General.AutoStart {
		t.Fatal("autoStart should persist true")
	}
	if _, ready := startup.Status(); !ready {
		t.Fatal("task should be reported ready after logon trigger update")
	}

	// Standard admin mode needs elevation to update the logon trigger.
	standardStore := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: false})
	standardBackend := &fakeAdminBackend{elevated: false, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	standardStartup, standardLogin, _ := newTestWindowsStartup(standardStore, standardBackend)
	err := standardStartup.ApplyAutoStart(true, func() error { return nil })
	if err == nil || err.Error() != i18n.T(i18n.AdminAutoStartNeedsAdmin) {
		t.Fatalf("standard ApplyAutoStart error = %v, want admin required", err)
	}
	if len(standardBackend.ensureCalls) != 0 || len(standardLogin.calls) != 0 {
		t.Fatalf("standard autoStart should not mutate task/login: ensures=%v login=%v", standardBackend.ensureCalls, standardLogin.calls)
	}

	// With admin mode off, autoStart uses the ordinary login item only.
	offStore := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: false})
	offBackend := &fakeAdminBackend{elevated: false, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	offStartup, offLogin, _ := newTestWindowsStartup(offStore, offBackend)
	persisted := false
	if err := offStartup.ApplyAutoStart(true, func() error { persisted = true; return nil }); err != nil {
		t.Fatalf("off ApplyAutoStart: %v", err)
	}
	if len(offBackend.ensureCalls) != 0 || len(offLogin.calls) != 1 || !offLogin.calls[0] || !persisted || !offLogin.enabled {
		t.Fatalf("off autoStart: ensures=%v login=%v persisted=%v enabled=%v", offBackend.ensureCalls, offLogin.calls, persisted, offLogin.enabled)
	}
}
