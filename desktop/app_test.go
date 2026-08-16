package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sober/desktop/adb"
)

// fakeExecutor records every adb invocation and answers the ones the install paths depend
// on. Broadcast results come back in the `data="…"` field the real `am broadcast` prints.
type fakeExecutor struct {
	calls           []string
	installsBlocked bool
	installErr      error

	// blockErr fails BLOCK_INSTALLS at the transport level (adb itself errors).
	blockErr error
	// blockSilentlyFails models the real hazard: the broadcast "succeeds" because
	// `am broadcast` always exits 0, while the receiver never applied the restriction.
	blockSilentlyFails bool
	// queryUnsupported models an admin older than GET_INSTALLS_BLOCKED (versionCode < 6):
	// it receives the broadcast, matches no branch, and sets no result data.
	queryUnsupported bool
	// retryErr fails the install attempted after the block has been lifted, so the restore
	// path can be exercised on an install that fails for an unrelated reason.
	retryErr error
	lifted   bool
}

func (f *fakeExecutor) Run(args ...string) (string, error) {
	action := ""
	for i, a := range args {
		if a == "-a" && i+1 < len(args) {
			action = args[i+1]
		}
	}
	switch action {
	case "com.sober.GET_INSTALLS_BLOCKED":
		f.calls = append(f.calls, "GET_INSTALLS_BLOCKED")
		if f.queryUnsupported {
			return "Broadcast completed: result=0", nil
		}
		return fmt.Sprintf("Broadcast completed: result=0, data=%q", boolStr(f.installsBlocked)), nil
	case "com.sober.ALLOW_INSTALLS":
		f.calls = append(f.calls, "ALLOW_INSTALLS")
		f.installsBlocked = false
		f.lifted = true
		return "Broadcast completed: result=0", nil
	case "com.sober.BLOCK_INSTALLS":
		f.calls = append(f.calls, "BLOCK_INSTALLS")
		if f.blockErr != nil {
			return "", f.blockErr
		}
		if !f.blockSilentlyFails {
			f.installsBlocked = true
		}
		return "Broadcast completed: result=0", nil
	}

	if len(args) > 0 && args[0] == "install" {
		f.calls = append(f.calls, "install")
		if f.lifted && f.retryErr != nil {
			return "", f.retryErr
		}
		if f.installErr != nil {
			return "", f.installErr
		}
		if f.installsBlocked {
			return "", fmt.Errorf("Exception occurred while executing 'install': " +
				"java.lang.SecurityException: User restriction prevents installing")
		}
		return "Success", nil
	}

	f.calls = append(f.calls, strings.Join(args, " "))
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

// The bug this guards: setup applies DISALLOW_INSTALL_APPS, `adb install` is refused under
// it, so an unbracketed update fails on every configured phone.
func TestUpdateAdminLiftsInstallBlockAroundTheInstall(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true}
	if err := newTestApp(f).UpdateAdmin(); err != nil {
		t.Fatalf("UpdateAdmin() on a phone with installs blocked: %v", err)
	}

	want := "install,ALLOW_INSTALLS,install,BLOCK_INSTALLS,GET_INSTALLS_BLOCKED"
	if got := strings.Join(f.calls, ","); got != want {
		t.Errorf("call sequence:\n got %s\nwant %s", got, want)
	}
	if !f.installsBlocked {
		t.Error("installs were left unblocked after the update")
	}
}

// An admin older than GET_INSTALLS_BLOCKED (versionCode 3-5) has the restriction but cannot
// answer the query. Deciding from the query would skip the lift on exactly the phones the
// update exists for, so the refusal itself has to drive it.
func TestUpdateAdminLiftsBlockWhenTheAdminCannotAnswerTheQuery(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true, queryUnsupported: true}
	err := newTestApp(f).UpdateAdmin()

	var lifted bool
	for _, c := range f.calls {
		if c == "ALLOW_INSTALLS" {
			lifted = true
		}
	}
	if !lifted {
		t.Fatalf("never lifted the block on an admin that cannot answer the query: %v (err=%v)", f.calls, err)
	}
	// The install itself succeeds; only the post-install confirmation can't be read, and
	// that has to surface rather than be assumed away.
	if err == nil {
		t.Error("expected the unconfirmable re-block to be reported")
	} else if !strings.Contains(err.Error(), "confirm") {
		t.Errorf("error should say the re-block could not be confirmed: %v", err)
	}
}

// A phone that never had the restriction must not come out of an install with one.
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

// The restriction has to go back on even when the install fails, or a failed update quietly
// leaves the phone able to install apps.
func TestUpdateAdminRestoresTheBlockWhenTheInstallFails(t *testing.T) {
	// Refused for the restriction, then the retry fails for an unrelated reason.
	f := &fakeExecutor{installsBlocked: true, retryErr: fmt.Errorf("device offline")}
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

// `am broadcast` exits 0 whatever the receiver did, so a re-block that silently failed on
// the phone must still be caught — by reading the restriction back, not by trusting adb.
func TestUpdateAdminCatchesASilentlyFailedReBlock(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true, blockSilentlyFails: true}
	err := newTestApp(f).UpdateAdmin()
	if err == nil {
		t.Fatal("a re-block that did not take was reported as success")
	}
	if !strings.Contains(err.Error(), "did not re-apply") {
		t.Errorf("error should say the phone did not re-apply the block: %v", err)
	}
}

// Transport-level failure of the re-block is reported too.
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

// After a failed re-block the phone is unblocked, so a retry would install cleanly and
// report success — silently normalising a phone left open. The owed re-block has to be
// settled first.
func TestRetryAfterFailedReBlockRestoresTheBlock(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true, blockSilentlyFails: true}
	app := newTestApp(f)
	if err := app.UpdateAdmin(); err == nil {
		t.Fatal("first attempt should have reported the failed re-block")
	}
	if !app.installBlockOwed {
		t.Fatal("app did not remember that the block still needs restoring")
	}

	// The phone now behaves — the retry must re-block rather than just succeeding.
	f.blockSilentlyFails = false
	f.calls = nil
	if err := app.UpdateAdmin(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if !f.installsBlocked {
		t.Error("retry left the phone able to install apps")
	}
	if app.installBlockOwed {
		t.Error("app still thinks a re-block is owed after restoring it")
	}
}

// The sideload path is the same hazard: its whole purpose is installing onto a locked-down
// phone.
func TestInstallAPKLiftsTheInstallBlock(t *testing.T) {
	f := &fakeExecutor{installsBlocked: true}
	if err := newTestApp(f).InstallAPK("/tmp/whatever.apk"); err != nil {
		t.Fatalf("InstallAPK() on a phone with installs blocked: %v", err)
	}
	if !f.installsBlocked {
		t.Error("installs were left unblocked after the sideload")
	}
}
