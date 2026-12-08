package adb_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/sober/desktop/adb"
)

// lockedRunner is fakeRunner with the locking the health tests need: they flip the
// runner's behaviour mid-poll, which races the poller goroutine reading it.
type lockedRunner struct {
	mu     sync.Mutex
	output string
	err    error
}

func (l *lockedRunner) Run(args ...string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.output, l.err
}

func (l *lockedRunner) set(output string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.output, l.err = output, err
}

type healthLog struct {
	mu   sync.Mutex
	seen []bool
	last error
}

func (h *healthLog) record(ok bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seen = append(h.seen, ok)
	h.last = err
}

func (h *healthLog) snapshot() ([]bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]bool(nil), h.seen...), h.last
}

// Health is reported on every poll, not only on changes — the receiver deduplicates,
// because it is the only place that sees the other writers of that state.
func TestPollerReportsHealthEveryPoll(t *testing.T) {
	runner := &lockedRunner{output: "List of devices attached\ntest-serial\tdevice\n"}
	log := &healthLog{}

	p := adb.NewPoller(runner, 20*time.Millisecond, func(bool, string) {})
	p.OnHealth = log.record
	p.Start()
	time.Sleep(200 * time.Millisecond)
	p.Stop()

	seen, _ := log.snapshot()
	if len(seen) < 2 {
		t.Fatalf("expected a report per poll, got %v", seen)
	}
	for i, ok := range seen {
		if !ok {
			t.Fatalf("report %d should be healthy, got %v", i, seen)
		}
	}
}

// Keeps reporting failure for as long as adb keeps failing. Latching after the first
// report would let an optimistic write elsewhere — a retry that marked adb ready — stand
// uncorrected while every poll was still failing.
func TestPollerKeepsReportingUnhealthyWhileAdbFails(t *testing.T) {
	runner := &lockedRunner{output: "List of devices attached\ntest-serial\tdevice\n"}
	log := &healthLog{}

	p := adb.NewPoller(runner, 20*time.Millisecond, func(bool, string) {})
	p.OnHealth = log.record
	p.Start()
	time.Sleep(100 * time.Millisecond)
	runner.set("", errors.New("adb devices: no such file or directory"))
	time.Sleep(150 * time.Millisecond)
	p.Stop()

	seen, lastErr := log.snapshot()
	if len(seen) < 2 {
		t.Fatalf("expected several reports, got %v", seen)
	}
	if !seen[0] {
		t.Errorf("expected the first report to be healthy, got %v", seen)
	}
	if seen[len(seen)-1] {
		t.Errorf("expected the last report to be unhealthy, got %v", seen)
	}
	// More than one failing report, so a stale "ready" written elsewhere is corrected
	// rather than latched.
	failures := 0
	for _, ok := range seen {
		if !ok {
			failures++
		}
	}
	if failures < 2 {
		t.Errorf("expected repeated unhealthy reports, got %v", seen)
	}
	// The cause has to survive to the UI — "adb is broken" with no reason is the exact
	// dead end this reporting exists to remove.
	if lastErr == nil {
		t.Error("expected the underlying adb error to be passed through")
	}
}

func TestPollerHealthRecoversWithoutRestart(t *testing.T) {
	runner := &lockedRunner{err: errors.New("adb unavailable")}
	log := &healthLog{}

	p := adb.NewPoller(runner, 20*time.Millisecond, func(bool, string) {})
	p.OnHealth = log.record
	p.Start()
	time.Sleep(100 * time.Millisecond)
	// adb comes back on its own — a later command forked a fresh daemon, or the user
	// freed the port. The banner has to clear without the app being restarted.
	runner.set("List of devices attached\ntest-serial\tdevice\n", nil)
	time.Sleep(150 * time.Millisecond)
	p.Stop()

	seen, _ := log.snapshot()
	if len(seen) < 2 {
		t.Fatalf("expected several reports, got %v", seen)
	}
	if seen[0] {
		t.Errorf("expected the first report to be unhealthy, got %v", seen)
	}
	if !seen[len(seen)-1] {
		t.Errorf("expected the last report to be healthy, got %v", seen)
	}
}

func TestPollerWithoutHealthCallbackStillPolls(t *testing.T) {
	runner := &lockedRunner{output: "List of devices attached\ntest-serial\tdevice\n"}
	connected := make(chan bool, 1)

	// OnHealth left nil: it is optional, and a nil call would panic inside the goroutine.
	p := adb.NewPoller(runner, 20*time.Millisecond, func(c bool, _ string) {
		select {
		case connected <- c:
		default:
		}
	})
	p.Start()
	defer p.Stop()

	select {
	case c := <-connected:
		if !c {
			t.Error("expected connected=true")
		}
	case <-time.After(time.Second):
		t.Fatal("poller never reported a connection")
	}
}
