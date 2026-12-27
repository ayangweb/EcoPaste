//go:build windows

package desktopapp

import (
	"context"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	win "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestSyncStoredReconcilesAdminAndLoginState(t *testing.T) {
	store := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	backend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`}
	startup, login, _ := newTestWindowsStartup(store, backend)
	login.enabled = true
	if err := startup.SyncStored(context.Background(), store); err != nil {
		t.Fatalf("SyncStored admin: %v", err)
	}
	if len(backend.ensureCalls) != 1 || !backend.ensureCalls[0].LogonTrigger || len(login.calls) != 1 || login.calls[0] {
		t.Fatalf("admin sync: ensures=%+v login=%v", backend.ensureCalls, login.calls)
	}
	if !reflect.DeepEqual(backend.removeRunCalls, []string{"com.ayangweb.eco-paste.dev"}) {
		t.Fatalf("removeRunCalls = %v", backend.removeRunCalls)
	}

	// Standard process with admin setting on and no task reports a sync error.
	standardStore := newAdminTestStore(t, settings.General{RunAsAdmin: true, AutoStart: true})
	standardBackend := &fakeAdminBackend{elevated: false, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, taskReady: false}
	standardStartup, standardLogin, _ := newTestWindowsStartup(standardStore, standardBackend)
	standardLogin.enabled = true
	err := standardStartup.SyncStored(context.Background(), standardStore)
	if err == nil || err.Error() != i18n.T(i18n.AdminSyncRequiresAdmin) {
		t.Fatalf("standard SyncStored error = %v, want admin required", err)
	}
	if len(standardLogin.calls) != 1 || standardLogin.calls[0] || standardLogin.enabled {
		t.Fatalf("standard sync should force login item off: calls=%v enabled=%v", standardLogin.calls, standardLogin.enabled)
	}

	// Turning admin mode off removes the task and restores the ordinary login item.
	offStore := newAdminTestStore(t, settings.General{RunAsAdmin: false, AutoStart: true})
	offBackend := &fakeAdminBackend{elevated: true, sid: "S-1-5-21-1", exe: `C:\Apps\EcoPaste.exe`, taskReady: true}
	offStartup, offLogin, _ := newTestWindowsStartup(offStore, offBackend)
	if err := offStartup.SyncStored(context.Background(), offStore); err != nil {
		t.Fatalf("SyncStored off elevated: %v", err)
	}
	wantName := win.AdminTaskName("com.ayangweb.eco-paste.dev", offBackend.sid)
	if !reflect.DeepEqual(offBackend.deleteCalls, []string{wantName}) {
		t.Fatalf("deleteCalls = %v, want [%s]", offBackend.deleteCalls, wantName)
	}
	if len(offLogin.calls) != 1 || !offLogin.calls[0] || !offLogin.enabled {
		t.Fatalf("off sync login: calls=%v enabled=%v", offLogin.calls, offLogin.enabled)
	}
}
