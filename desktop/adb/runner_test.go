package adb_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sober/desktop/adb"
)

func TestRunnerExtractsBinary(t *testing.T) {
	adb.SetBinary([]byte("fake-adb-content"))
	r, err := adb.NewRunner()
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}
	if r.Path() == "" {
		t.Fatal("runner path should not be empty after extraction")
	}
}

func TestRunnerExtractsCompanionsNextToBinary(t *testing.T) {
	adb.SetBinary([]byte("fake-adb-content"))
	adb.SetCompanions(map[string][]byte{"AdbWinApi.dll": []byte("fake-dll")})
	t.Cleanup(func() { adb.SetCompanions(nil) })

	r, err := adb.NewRunner()
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(r.Path()), "AdbWinApi.dll"))
	if err != nil {
		t.Fatalf("companion not extracted next to adb: %v", err)
	}
	if string(got) != "fake-dll" {
		t.Fatalf("companion content = %q, want %q", got, "fake-dll")
	}
}
