//go:build device

// On-device test for the install paths. Excluded from normal builds and from CI by the
// `device` build tag — it needs a real phone with SoberAdmin as Device Owner.
//
//	go test ./... -tags device -run TestDeviceUpdateAdmin -v
//
// It exists because the install-block bug in #12 is invisible to a fake: the fake refuses
// installs because it was told to, while the phone refuses because of a framework
// restriction, and only the phone can show whether the recovery works — in particular
// whether the receiver is reachable again immediately after `install -r` has replaced it.
package main

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/sober/desktop/adb"
)

// systemAdb runs the adb on PATH, mirroring what adb.Runner does with the embedded binary.
type systemAdb struct{ t *testing.T }

func (s systemAdb) Run(args ...string) (string, error) {
	out, err := exec.Command("adb", args...).CombinedOutput()
	s.t.Logf("adb %s -> %v", strings.Join(args, " "), err)
	if err != nil {
		// Must fold the output into the error exactly as adb.Runner.Run does. The
		// restriction is only identifiable from that text — a bare "exit status 1"
		// carries nothing to match on, and the lift would never fire.
		return "", fmt.Errorf("adb %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func TestDeviceUpdateAdmin(t *testing.T) {
	commands := adb.NewCommands(systemAdb{t})
	app := &App{connected: true, commands: commands, appManager: commands}

	before, err := commands.GetInstalledAdminVersionCode()
	if err != nil {
		t.Fatalf("reading the installed versionCode: %v", err)
	}
	blockedBefore, err := commands.GetInstallsBlocked()
	if err != nil {
		t.Fatalf("reading the install restriction: %v", err)
	}
	t.Logf("before: versionCode=%d installsBlocked=%v (bundled=%d)", before, blockedBefore, BundledAdminVersion)

	if before >= BundledAdminVersion {
		t.Skipf("phone already at versionCode %d; nothing to update", before)
	}
	if !blockedBefore {
		t.Skip("installs are not blocked on this phone, so this would not exercise the bug")
	}

	if err := app.UpdateAdmin(); err != nil {
		t.Fatalf("UpdateAdmin() on a phone with installs blocked: %v", err)
	}

	after, err := commands.GetInstalledAdminVersionCode()
	if err != nil {
		t.Fatalf("reading the versionCode back: %v", err)
	}
	blockedAfter, err := commands.GetInstallsBlocked()
	if err != nil {
		t.Fatalf("reading the restriction back: %v", err)
	}
	t.Logf("after:  versionCode=%d installsBlocked=%v", after, blockedAfter)

	if after != BundledAdminVersion {
		t.Errorf("admin did not update: versionCode %d, wanted %d", after, BundledAdminVersion)
	}
	// The restriction going back on is the part the fake cannot vouch for: the re-block is
	// broadcast to a receiver that `install -r` has just replaced.
	if !blockedAfter {
		t.Error("installs were left unblocked on the phone after the update")
	}
	if app.installBlockOwed {
		t.Error("app still believes a re-block is owed")
	}
}
