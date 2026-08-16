package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sober/desktop/adb"
)

// fakeExecutor records every adb invocation and answers the ones UpdateAdmin depends on.
// Broadcast results come back in the `data="…"` field the real `am broadcast` prints.
type fakeExecutor struct {
	calls           []string
	installsBlocked bool
	installErr      error
	blockErr        error
}

func (f *fakeExecutor) Run(args ...string) (string, error) {
	joined := strings.Join(args, " ")

	action := ""
	for i, a := range args {
		if a == "-a" && i+1 < len(args) {
			action = args[i+1]
		}
	}
	switch action {
	case "com.sober.GET_INSTALLS_BLOCKED":
		f.calls = append(f.calls, "GET_INSTALLS_BLOCKED")
		return fmt.Sprintf("Broadcast completed: result=0, data=%q", boolStr(f.installsBlocked)), nil
	case "com.sober.ALLOW_INSTALLS":
		f.calls = append(f.calls, "ALLOW_INSTALLS")
		f.installsBlocked = false
		return "Broadcast completed: result=0", nil
	case "com.sober.BLOCK_INSTALLS":
		f.calls = append(f.calls, "BLOCK_INSTALLS")
		if f.blockErr != nil {
			return "", f.blockErr
		}
		f.installsBlocked = true
		return "Broadcast completed: result=0", nil
	}

	if len(args) > 0 && args[0] == "install" {
		f.calls = append(f.calls, "install")
		if f.installErr != nil {
			return "", f.installErr
		}
		// The real framework refuses here when DISALLOW_INSTALL_APPS is still set.
		if f.installsBlocked {
			return "", fmt.Errorf("SecurityException: User restriction prevents installing")
		}
		return "Success", nil
	}

	f.calls = append(f.calls, joined)
	return "", nil
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func newTestApp(f *fakeExecutor) *App {
	commands := adb.NewCommands(f)
	return &App{connected: true, commands: commands, appManager: commands}
}

// The bug this guards: setup applies DISALLOW_INSTALL_APPS, and `adb install` is refused
// under it, so an unbracketed UpdateAdmin fails on every configured phone.
func TestUpdateAdminLiftsInstallBlockAroundTheInstall(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true}
	if err := newTestApp(f).UpdateAdmin(); err != nil {
		t.Fatalf("UpdateAdmin() on a phone with installs blocked: %v", err)
	}

	want := []string{"GET_INSTALLS_BLOCKED", "ALLOW_INSTALLS", "install", "BLOCK_INSTALLS"}
	if got := strings.Join(f.calls, ","); got != strings.Join(want, ",") {
		t.Errorf("call sequence:\n got %v\nwant %v", f.calls, want)
	}
	if !f.installsBlocked {
		t.Error("installs were left unblocked after the update")
	}
}

// A phone that never had the restriction must not come out of an update with one.
func TestUpdateAdminLeavesAnUnblockedPhoneUnblocked(t *testing.T) {
	f := &fakeExecutor{installsBlocked: false}
	if err := newTestApp(f).UpdateAdmin(); err != nil {
		t.Fatalf("UpdateAdmin() on an unrestricted phone: %v", err)
	}

	for _, c := range f.calls {
		if c == "ALLOW_INSTALLS" || c == "BLOCK_INSTALLS" {
			t.Errorf("touched the install restriction on a phone that did not have it: %v", f.calls)
		}
	}
}

// The restriction has to go back on even when the install itself fails, or a failed
// update quietly leaves the phone able to install apps.
func TestUpdateAdminRestoresTheBlockWhenTheInstallFails(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true, installErr: fmt.Errorf("device offline")}
	err := newTestApp(f).UpdateAdmin()
	if err == nil {
		t.Fatal("expected the install failure to surface")
	}
	if !strings.Contains(err.Error(), "device offline") {
		t.Errorf("install error was swallowed: %v", err)
	}
	if !f.installsBlocked {
		t.Error("installs were left unblocked after a failed update")
	}
}

// Failing to re-block is more serious than a failed update, so it must not pass silently
// just because the install worked.
func TestUpdateAdminReportsAFailureToReBlock(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true, blockErr: fmt.Errorf("broadcast failed")}
	err := newTestApp(f).UpdateAdmin()
	if err == nil {
		t.Fatal("expected a failed re-block to surface even though the install succeeded")
	}
	if !strings.Contains(err.Error(), "re-blocked") {
		t.Errorf("error does not explain that installs are still open: %v", err)
	}
}
