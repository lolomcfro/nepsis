package adb

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// serverStartTimeout bounds the ADB server bring-up. Forking the daemon normally takes
// well under a second, but a wedged adb never returns at all, and this runs before the
// first device poll — without a bound, the app waits on it indefinitely.
const serverStartTimeout = 20 * time.Second

// serverWaitDelay is how long Wait may keep reading a killed command's output pipe.
// It has to be non-zero for serverStartTimeout to mean anything — see runBounded.
const serverWaitDelay = 2 * time.Second

// Runner executes ADB commands using the bundled ADB binary.
type Runner struct {
	path string
}

// adbBinary is set at startup by main package via SetBinary.
var adbBinary []byte

// adbCompanions holds files that must sit next to the ADB binary, keyed by
// file name. On Windows adb.exe imports AdbWinApi.dll at load time and will not
// start without it; Windows looks for it in the executable's own directory.
var adbCompanions map[string][]byte

// SetBinary injects the platform-appropriate ADB binary bytes.
// Must be called before NewRunner().
func SetBinary(b []byte) {
	adbBinary = b
}

// SetCompanions injects files to extract alongside the ADB binary, keyed by
// file name. Must be called before NewRunner().
func SetCompanions(files map[string][]byte) {
	adbCompanions = files
}

// NewSystemRunner returns a Runner using the system `adb` binary from PATH.
// Returns an error if `adb` is not found in PATH.
func NewSystemRunner() (*Runner, error) {
	for _, name := range []string{"adb", "adb.exe"} {
		if path, err := exec.LookPath(name); err == nil {
			return &Runner{path: path}, nil
		}
	}
	return nil, fmt.Errorf("adb not found in PATH: adb or adb.exe")
}

// NewAutoRunner returns a Runner using the system `adb` if available,
// otherwise extracts and uses the bundled binary.
func NewAutoRunner() (*Runner, error) {
	if r, err := NewSystemRunner(); err == nil {
		return r, nil
	}
	return NewRunner()
}

// NewRunner extracts the bundled ADB binary to a temp file and returns a Runner.
func NewRunner() (*Runner, error) {
	if len(adbBinary) == 0 {
		return nil, fmt.Errorf("ADB binary not set — call adb.SetBinary() first")
	}

	dir, err := os.MkdirTemp("", "sober-adb-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}

	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	path := filepath.Join(dir, name)

	if err := os.WriteFile(path, adbBinary, 0755); err != nil {
		return nil, fmt.Errorf("write adb binary: %w", err)
	}

	for file, data := range adbCompanions {
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(file)), data, 0644); err != nil {
			return nil, fmt.Errorf("write %s: %w", file, err)
		}
	}

	return &Runner{path: path}, nil
}

// Path returns the path to the extracted ADB binary.
func (r *Runner) Path() string {
	return r.path
}

// Run executes an ADB command with the given arguments and returns combined output.
func (r *Runner) Run(args ...string) (string, error) {
	cmd := exec.Command(r.path, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("adb %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

// StartServer starts the ADB server if one is not already running. It is idempotent:
// adb no-ops when a server of a matching version already holds port 5037.
func (r *Runner) StartServer() error {
	_, err := r.runBounded("start-server")
	return err
}

// KillServer stops the running ADB server, if any.
func (r *Runner) KillServer() error {
	_, err := r.runBounded("kill-server")
	return err
}

// EnsureServer guarantees an ADB server is up before the first device poll.
//
// This is not what makes adb work — every adb client command already forks a daemon on
// demand, so the server would come up by itself at the first poll either way. What doing
// it once, up front, buys is a *diagnosable* failure: otherwise an adb that cannot run at
// all looks exactly like a phone that is merely unplugged, and the app sits on "No device
// connected" forever with nothing to tell the user.
//
// A stale server still holding port 5037 is the one case adb will not clear on its own —
// it auto-restarts the server only on a version mismatch — so a failed start is retried
// once through kill-server.
func (r *Runner) EnsureServer() error {
	startErr := r.StartServer()
	if startErr == nil {
		return nil
	}

	// A failed start-server does not by itself mean the daemon is unusable: it also fails
	// on things that have nothing to do with the server, like an unwritable ~/.android or
	// a transient fork failure. Confirm adb is really unreachable before killing anything.
	//
	// This matters because NewAutoRunner prefers the system adb, so port 5037 usually
	// holds a daemon shared with Android Studio, scrcpy, and every open adb shell.
	// kill-server would drop all of them mid-operation to fix a problem we had not yet
	// established was the server's.
	if _, probeErr := r.runBounded("devices"); probeErr == nil {
		return nil
	}

	if killErr := r.KillServer(); killErr != nil {
		return fmt.Errorf("adb server would not start (%w), and kill-server failed too: %v", startErr, killErr)
	}
	if retryErr := r.StartServer(); retryErr != nil {
		return fmt.Errorf("adb server would not start even after kill-server: %w", retryErr)
	}
	return nil
}

// runBounded runs an adb subcommand under serverStartTimeout. It is kept separate from
// Run because Run is deliberately unbounded — installs and reboots are legitimately slow
// — while everything on the startup path must not be able to hang the app.
func (r *Runner) runBounded(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serverStartTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, r.path, args...)
	// Required for the deadline to actually bite. start-server forks the long-lived
	// daemon, which inherits this command's stdout/stderr, so the pipe CombinedOutput
	// reads from stays open for as long as that daemon lives — potentially forever.
	// Cancelling the context kills only the adb client; without a WaitDelay, Wait would
	// go on blocking on the inherited pipe and the timeout below would never be reached.
	cmd.WaitDelay = serverWaitDelay

	out, err := cmd.CombinedOutput()
	joined := strings.Join(args, " ")
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("adb %s timed out after %s", joined, serverStartTimeout)
	}
	if err != nil {
		return "", fmt.Errorf("adb %s: %w\n%s", joined, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
