package adb_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/sober/desktop/adb"
)

// The contacts feature could strand a plaintext address book in the exchange directory —
// the import handler only deleted its VCF after a successful parse, and the export file
// outlived any poll that timed out. Both sides of that feature are gone, so this cleanup
// is the only thing left that would ever remove them.
func TestRemoveLegacyContactFilesDeletesBothVcfs(t *testing.T) {
	r := &recordingRunner{responses: map[string]string{"rm": ""}}
	adb.NewCommands(r).RemoveLegacyContactFiles()

	const exchangeDir = "/sdcard/Android/data/com.sober.admin/files"
	for _, want := range []string{
		exchangeDir + "/sober_contacts.vcf",
		exchangeDir + "/sober_contacts_restore.vcf",
	} {
		found := false
		for _, call := range r.calls {
			joined := strings.Join(call, " ")
			if strings.Contains(joined, want) && strings.Contains(joined, "rm") {
				found = true
			}
		}
		if !found {
			t.Errorf("never removed %s; calls: %v", want, r.calls)
		}
	}
}

// A phone that never used the feature has nothing to delete, and one that is wedged should
// not stop the app connecting. rm -f already exits cleanly on a missing file; this pins the
// behaviour when the runner itself fails.
func TestRemoveLegacyContactFilesIgnoresRunnerErrors(t *testing.T) {
	r := &fakeRunner{err: errors.New("adb fail")}
	adb.NewCommands(r).RemoveLegacyContactFiles() // must not panic
	if len(r.calls) != 2 {
		t.Errorf("expected both removals attempted, got %d calls", len(r.calls))
	}
}
