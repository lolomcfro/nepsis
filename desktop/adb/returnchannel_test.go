package adb_test

import (
	"fmt"
	"testing"

	"github.com/sober/desktop/adb"
)

// recordingRunner captures every invocation so a test can assert on the whole command
// sequence, not just on the return value.
type recordingRunner struct {
	calls     [][]string
	responses map[string]string
}

func (r *recordingRunner) Run(args ...string) (string, error) {
	r.calls = append(r.calls, args)
	for _, arg := range args {
		if resp, ok := r.responses[arg]; ok {
			return resp, nil
		}
	}
	return "", fmt.Errorf("unexpected args: %v", args)
}

// The admin's file-based return channel used to be read with `adb run-as`, which only works
// against a debuggable build. That single dependency is why the release APK shipped
// debuggable for years, which in turn left the app's private storage and its logcat readable
// by anyone with USB access. Reintroducing run-as anywhere would quietly force debuggable
// back on, so fail here rather than in a release.
func TestReturnChannelNeverUsesRunAs(t *testing.T) {
	const exchangeDir = "/sdcard/Android/data/com.sober.admin/files"

	cases := []struct {
		name     string
		payload  string
		wantFile string
		invoke   func(*adb.Commands) error
	}{
		{
			name:     "ListApps",
			payload:  `[{"package":"com.foo","label":"Foo","icon":"","hidden":false}]`,
			wantFile: exchangeDir + "/sober_apps.json",
			invoke:   func(c *adb.Commands) error { _, err := c.ListApps(); return err },
		},
		{
			name:     "GetBlockedDomains",
			payload:  `["example.com"]`,
			wantFile: exchangeDir + "/sober_blocked_domains.json",
			invoke:   func(c *adb.Commands) error { _, err := c.GetBlockedDomains(); return err },
		},
		{
			name:     "ExportContacts",
			payload:  "BEGIN:VCARD\nEND:VCARD",
			wantFile: exchangeDir + "/sober_contacts.vcf",
			invoke:   func(c *adb.Commands) error { _, err := c.ExportContacts(); return err },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &recordingRunner{responses: map[string]string{
				"list-owners": "com.sober.admin/.AdminReceiver",
				"broadcast":   "",
				"cat":         tc.payload,
				"rm":          "",
			}}
			if err := tc.invoke(adb.NewCommands(r)); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}

			sawFile := false
			for _, call := range r.calls {
				for _, arg := range call {
					if arg == "run-as" {
						t.Fatalf("%s issued run-as: %v", tc.name, call)
					}
					if arg == tc.wantFile {
						sawFile = true
					}
				}
			}
			if !sawFile {
				t.Errorf("%s never read %s; calls: %v", tc.name, tc.wantFile, r.calls)
			}
		})
	}
}

// ImportContacts pushes the VCF into the same directory it later reads its result from.
// Kept separate from the table above because it is the one command that writes to the phone.
func TestImportContactsUsesExchangeDir(t *testing.T) {
	const exchangeDir = "/sdcard/Android/data/com.sober.admin/files"

	r := &recordingRunner{responses: map[string]string{
		"list-owners": "com.sober.admin/.AdminReceiver",
		"push":        "",
		"broadcast":   "",
		"cat":         `{"success":true,"count":3}`,
		"rm":          "",
	}}
	if err := adb.NewCommands(r).ImportContacts("/tmp/contacts.vcf"); err != nil {
		t.Fatalf("ImportContacts: %v", err)
	}

	wantPush := exchangeDir + "/sober_contacts_restore.vcf"
	wantResult := exchangeDir + "/sober_import_result.json"
	sawPush, sawResult := false, false
	for _, call := range r.calls {
		for _, arg := range call {
			if arg == "run-as" {
				t.Fatalf("ImportContacts issued run-as: %v", call)
			}
			if arg == wantPush {
				sawPush = true
			}
			if arg == wantResult {
				sawResult = true
			}
		}
	}
	if !sawPush {
		t.Errorf("never pushed to %s; calls: %v", wantPush, r.calls)
	}
	if !sawResult {
		t.Errorf("never read %s; calls: %v", wantResult, r.calls)
	}
}
