package adb_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sober/desktop/adb"
)

// newScriptedRunner installs script as the "bundled adb binary" and returns a Runner that
// executes it. NewRunner already writes the injected bytes out at 0755, so a shell script
// runs exactly where a real adb would — which is what makes EnsureServer's retry path
// testable without an actual device or daemon.
func newScriptedRunner(t *testing.T, script string) *adb.Runner {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake adb is a POSIX shell script")
	}
	adb.SetBinary([]byte(script))
	r, err := adb.NewRunner()
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}
	return r
}

func TestEnsureServerSucceedsWhenStartServerWorks(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	t.Setenv("NEPSIS_TEST_LOG", log)

	r := newScriptedRunner(t, `#!/bin/sh
echo "$1" >> "$NEPSIS_TEST_LOG"
exit 0
`)

	if err := r.EnsureServer(); err != nil {
		t.Fatalf("EnsureServer: %v", err)
	}

	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("reading call log: %v", err)
	}
	// A healthy start must not touch kill-server: killing a working server would drop
	// every other adb client on the machine along with it.
	if strings.TrimSpace(string(got)) != "start-server" {
		t.Errorf("expected only start-server, got %q", got)
	}
}

func TestEnsureServerRetriesThroughKillServer(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NEPSIS_TEST_MARKER", filepath.Join(dir, "killed"))
	t.Setenv("NEPSIS_TEST_LOG", filepath.Join(dir, "calls"))

	// Models a stale server squatting on port 5037: start-server fails and the daemon is
	// genuinely unreachable, so `devices` fails too. Only kill-server clears it.
	r := newScriptedRunner(t, `#!/bin/sh
echo "$1" >> "$NEPSIS_TEST_LOG"
case "$1" in
  start-server|devices)
    [ -f "$NEPSIS_TEST_MARKER" ] && exit 0
    echo "cannot bind listener" >&2
    exit 1
    ;;
  kill-server)
    touch "$NEPSIS_TEST_MARKER"
    exit 0
    ;;
esac
exit 0
`)

	if err := r.EnsureServer(); err != nil {
		t.Fatalf("EnsureServer should recover after kill-server, got: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatalf("reading call log: %v", err)
	}
	want := "start-server\ndevices\nkill-server\nstart-server"
	if strings.TrimSpace(string(got)) != want {
		t.Errorf("expected calls %q, got %q", want, got)
	}
}

// The dangerous case: start-server fails for a reason of its own while the daemon on
// port 5037 is perfectly healthy. That daemon is usually shared with Android Studio and
// any open adb shell, so killing it to "fix" a problem it is not causing would break
// unrelated tools. EnsureServer must notice adb still answers and leave it alone.
func TestEnsureServerLeavesAWorkingDaemonAlone(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	t.Setenv("NEPSIS_TEST_LOG", log)

	r := newScriptedRunner(t, `#!/bin/sh
echo "$1" >> "$NEPSIS_TEST_LOG"
case "$1" in
  start-server)
    echo "cannot create ~/.android: permission denied" >&2
    exit 1
    ;;
  devices)
    echo "List of devices attached"
    exit 0
    ;;
esac
exit 0
`)

	if err := r.EnsureServer(); err != nil {
		t.Fatalf("adb still answers, so EnsureServer should succeed, got: %v", err)
	}

	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("reading call log: %v", err)
	}
	if strings.Contains(string(got), "kill-server") {
		t.Errorf("a reachable daemon must not be killed, calls were %q", got)
	}
}

func TestEnsureServerReportsPersistentFailure(t *testing.T) {
	// kill-server succeeds so the retry is genuinely reached; start-server and the probe
	// never do, as when a non-adb process holds port 5037 and killing the daemon changes
	// nothing.
	r := newScriptedRunner(t, `#!/bin/sh
if [ "$1" = "kill-server" ]; then exit 0; fi
echo "cannot bind listener: address in use" >&2
exit 1
`)

	err := r.EnsureServer()
	if err == nil {
		t.Fatal("expected an error when start-server never succeeds")
	}
	// The banner shows this text verbatim, so it has to name both what failed and that
	// the obvious remedy was already tried.
	if !strings.Contains(err.Error(), "even after kill-server") {
		t.Errorf("error should say the retry was attempted, got: %v", err)
	}
	if !strings.Contains(err.Error(), "address in use") {
		t.Errorf("error should carry adb's own output, got: %v", err)
	}
}
