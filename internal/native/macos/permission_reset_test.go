//go:build darwin

package macos

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestResetPermissionScopesCommandToBundleAndService(t *testing.T) {
	for _, test := range []struct {
		permission core.Permission
		service    string
	}{
		{core.PermissionAccessibility, "Accessibility"},
		{core.PermissionFullDiskAccess, "SystemPolicyAllFiles"},
	} {
		t.Run(string(test.permission), func(t *testing.T) {
			var calls int
			started := time.Now()
			err := resetPermission(context.Background(), test.permission, "com.ayangweb.eco-paste.dev",
				func(ctx context.Context, path string, args ...string) error {
					calls++
					if path != "/usr/bin/tccutil" || !slices.Equal(args, []string{"reset", test.service, "com.ayangweb.eco-paste.dev"}) {
						t.Fatalf("command = %q %q", path, args)
					}
					deadline, bounded := ctx.Deadline()
					if !bounded || deadline.After(started.Add(permissionResetTimeout+time.Second)) || !deadline.After(started) {
						t.Fatalf("unbounded reset context: deadline %v, bounded %t", deadline, bounded)
					}
					return nil
				})
			if err != nil || calls != 1 {
				t.Fatalf("reset = %v, calls %d", err, calls)
			}
		})
	}
}

func TestResetPermissionRejectsUnscopedOrInvalidRequests(t *testing.T) {
	run := func(context.Context, string, ...string) error {
		t.Fatal("invalid reset reached tccutil")
		return nil
	}
	for _, bundleID := range []string{"", " ", "com.example app", " com.example.app", "com.example.app\n", "com..example", ".com.example", "com.example.", "--help", "com.-example", "com.example/app", "com.example_app"} {
		t.Run(bundleID, func(t *testing.T) {
			if err := resetPermission(context.Background(), core.PermissionAccessibility, bundleID, run); err == nil {
				t.Fatal("invalid bundle identifier accepted")
			}
		})
	}
	if err := resetPermission(context.Background(), core.PermissionCamera, "com.example.app", run); err == nil {
		t.Fatal("unsupported permission accepted")
	}
}

func TestResetPermissionPreservesExecutionFailure(t *testing.T) {
	failure := errors.New("process failed")
	err := resetPermission(context.Background(), core.PermissionAccessibility, "com.example.app",
		func(context.Context, string, ...string) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("execution error = %v", err)
	}
}

func TestResetPermissionRespectsCancellationAndParentDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := resetPermission(ctx, core.PermissionAccessibility, "com.example.app",
		func(context.Context, string, ...string) error {
			t.Fatal("canceled reset started a process")
			return nil
		})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled reset = %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	err = resetPermission(ctx, core.PermissionAccessibility, "com.example.app",
		func(ctx context.Context, _ string, _ ...string) error {
			cancel()
			<-ctx.Done()
			return errors.New("process killed")
		})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled process = %v", err)
	}

	deadline := time.Now().Add(time.Second)
	ctx, cancel = context.WithDeadline(context.Background(), deadline)
	defer cancel()
	err = resetPermission(ctx, core.PermissionFullDiskAccess, "com.example.app",
		func(ctx context.Context, _ string, _ ...string) error {
			if got, _ := ctx.Deadline(); got != deadline {
				t.Errorf("parent deadline = %v, want %v", got, deadline)
			}
			return nil
		})
	if err != nil {
		t.Fatalf("bounded reset = %v", err)
	}
}
