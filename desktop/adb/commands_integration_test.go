//go:build integration

package adb_test

import (
	"testing"

	"github.com/sober/desktop/adb"
)

func TestListAppsIntegration(t *testing.T) {
	runner, err := adb.NewSystemRunner()
	if err != nil {
		t.Fatalf("NewSystemRunner: %v", err)
	}

	// Diagnostic: show raw broadcast output
	out, err := runner.Run("shell", "am", "broadcast",
		"-a", "com.sober.LIST_APPS",
		"-n", "com.sober.admin/.CommandReceiver",
	)
	t.Logf("raw broadcast output: %q err: %v", out, err)

	// Also check device owner status
	owners, _ := runner.Run("shell", "dpm", "list-owners")
	t.Logf("dpm list-owners: %q", owners)

	c := adb.NewCommands(runner)
	apps, err := c.ListApps()
	if err != nil {
		t.Fatalf("ListApps failed: %v", err)
	}
	if len(apps) == 0 {
		t.Fatal("expected at least one app, got empty list")
	}
	for _, app := range apps {
		t.Logf("  app: %s (%s) hidden=%v", app.Package, app.Label, app.Hidden)
	}
}

// TestBlockedDomainsIntegration exercises the block-list commands the desktop UI calls
// against a real attached phone. It restores whatever list was there when it started.
//
//	cd desktop && go test -tags integration ./adb -run Integration -v
func TestBlockedDomainsIntegration(t *testing.T) {
	runner, err := adb.NewSystemRunner()
	if err != nil {
		t.Fatalf("NewSystemRunner: %v", err)
	}
	c := adb.NewCommands(runner)

	before, err := c.GetBlockedDomains()
	if err != nil {
		t.Fatalf("GetBlockedDomains (initial): %v", err)
	}
	t.Logf("block list before: %v", before)

	// Go through NormalizeDomain exactly as App.AddBlockedDomain does, so this covers
	// the pasted-URL path the user actually types into the UI.
	domain, err := adb.NormalizeDomain("https://www.nepsis-integration-test.example/some/path?q=1")
	if err != nil {
		t.Fatalf("NormalizeDomain: %v", err)
	}
	if domain != "nepsis-integration-test.example" {
		t.Fatalf("normalized to %q, want nepsis-integration-test.example", domain)
	}

	// Always put the phone back the way we found it.
	defer func() {
		_ = c.RemoveBlockedDomain(domain)
		after, err := c.GetBlockedDomains()
		if err != nil {
			t.Errorf("GetBlockedDomains (cleanup): %v", err)
			return
		}
		if len(after) != len(before) {
			t.Errorf("did not restore block list: before %v, after %v", before, after)
		}
	}()

	if err := c.AddBlockedDomain(domain); err != nil {
		t.Fatalf("AddBlockedDomain: %v", err)
	}
	withDomain, err := c.GetBlockedDomains()
	if err != nil {
		t.Fatalf("GetBlockedDomains (after add): %v", err)
	}
	if !contains(withDomain, domain) {
		t.Fatalf("added %q but list is %v", domain, withDomain)
	}
	t.Logf("block list after add: %v", withDomain)

	if err := c.RemoveBlockedDomain(domain); err != nil {
		t.Fatalf("RemoveBlockedDomain: %v", err)
	}
	withoutDomain, err := c.GetBlockedDomains()
	if err != nil {
		t.Fatalf("GetBlockedDomains (after remove): %v", err)
	}
	if contains(withoutDomain, domain) {
		t.Fatalf("removed %q but list is still %v", domain, withoutDomain)
	}
	t.Logf("block list after remove: %v", withoutDomain)
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
