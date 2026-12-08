package adb_test

import "sync"

// fakeRunner records the adb invocations a Commands or Poller makes and replays a canned
// result. Locked because the Poller calls Run from its own goroutine while the test that
// owns it changes the canned result mid-run.
type fakeRunner struct {
	mu     sync.Mutex
	calls  [][]string
	output string
	err    error
}

func (f *fakeRunner) Run(args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, args)
	return f.output, f.err
}

// setOutput swaps the canned result. Use this rather than assigning to the field once
// anything is polling the runner.
func (f *fakeRunner) setOutput(output string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.output = output
}

// connLog captures Poller.onChange calls. Poller.Stop only signals the goroutine, it does
// not wait for it, so a test reading plain captured variables after Stop races whatever
// poll is still in flight. Everything the callback touches goes through here instead.
type connLog struct {
	mu        sync.Mutex
	calls     int
	connected bool
	serial    string
}

func (c *connLog) record(connected bool, serial string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.connected = connected
	c.serial = serial
}

func (c *connLog) snapshot() (calls int, connected bool, serial string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls, c.connected, c.serial
}
