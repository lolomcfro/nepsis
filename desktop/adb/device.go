package adb

import (
	"strings"
	"time"
)

// ParseDevices parses the output of `adb devices` and returns authorized device serials.
func ParseDevices(output string) []string {
	var devices []string
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == "device" {
			devices = append(devices, fields[0])
		}
	}
	return devices
}

// Poller polls for connected ADB devices on a fixed interval.
type Poller struct {
	runner   Executor
	interval time.Duration
	onChange func(connected bool, serial string)
	stop     chan struct{}

	// OnHealth, when set, reports whether the poll could reach adb at all, which is a
	// different condition from reaching it and finding no phone. Both end up as
	// "disconnected" through onChange, so without this the UI cannot tell a broken adb
	// from an unplugged cable. Set before Start.
	//
	// Called on every poll, not only on changes. Deduplicating here would mean holding a
	// second, private copy of a state the receiver also writes from elsewhere — startup
	// and a user-driven retry both set it — and the two would drift: once this loop
	// believed it had already reported "unhealthy", a retry that optimistically marked
	// adb ready could never be corrected by the polls that keep failing. The receiver is
	// the only place that sees every writer, so it does the deduplicating.
	OnHealth func(ok bool, err error)
}

// NewPoller creates a Poller that calls onChange when connection state changes.
func NewPoller(r Executor, interval time.Duration, onChange func(bool, string)) *Poller {
	return &Poller{
		runner:   r,
		interval: interval,
		onChange: onChange,
		stop:     make(chan struct{}),
	}
}

// Start begins polling in a background goroutine.
func (p *Poller) Start() {
	go func() {
		var lastSerial string
		reportHealth := func(ok bool, err error) {
			if p.OnHealth != nil {
				p.OnHealth(ok, err)
			}
		}

		for {
			select {
			case <-p.stop:
				return
			case <-time.After(p.interval):
				out, err := p.runner.Run("devices")
				if err != nil {
					reportHealth(false, err)
					if lastSerial != "" {
						lastSerial = ""
						p.onChange(false, "")
					}
					continue
				}
				reportHealth(true, nil)
				devices := ParseDevices(out)
				if len(devices) > 0 && devices[0] != lastSerial {
					lastSerial = devices[0]
					p.onChange(true, lastSerial)
				} else if len(devices) == 0 && lastSerial != "" {
					lastSerial = ""
					p.onChange(false, "")
				}
			}
		}
	}()
}

// Stop halts the polling goroutine.
func (p *Poller) Stop() {
	close(p.stop)
}
