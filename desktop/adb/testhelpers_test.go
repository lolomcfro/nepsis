package adb_test

type fakeRunner struct {
	calls  [][]string
	output string
	err    error
}

func (f *fakeRunner) Run(args ...string) (string, error) {
	f.calls = append(f.calls, args)
	return f.output, f.err
}

// funcRunner dispatches each invocation to a caller-supplied function. Needed where one
// command must fail while another succeeds — fakeRunner returns the same result for every
// call, and callTrackingRunner cannot return an error for a chosen command.
type funcRunner struct {
	calls [][]string
	fn    func(args ...string) (string, error)
}

func (f *funcRunner) Run(args ...string) (string, error) {
	f.calls = append(f.calls, args)
	return f.fn(args...)
}

// hasArg reports whether an ADB invocation contains the given argument.
func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
