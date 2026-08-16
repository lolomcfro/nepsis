package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The in-app Third-Party Notices doc is the only copy of these notices a user of
// a distributed build ever sees — the desktop ships as a single binary with no
// NOTICE file alongside it, and Apache-2.0 §4(d) requires the attributions reach
// recipients. So the doc has to carry the root NOTICE verbatim, and this test
// exists to stop the two drifting apart.
//
// Run with -update to regenerate the doc after editing NOTICE.

var update = flag.Bool("update", false, "regenerate the in-app notices doc from NOTICE")

const (
	noticePath = "../NOTICE"
	docPath    = "frontend/src/docs/about/third-party-notices.md"

	docPreamble = `# Third-Party Notices

Nepsis and the SoberAdmin app installed on your phone include open-source software from other authors. The notices below are reproduced in full, as their licenses require.

Nepsis itself is proprietary software. These notices apply only to the third-party components listed.

` + "```\n"

	docSuffix = "```\n"
)

func renderDoc(notice string) string {
	return docPreamble + notice + docSuffix
}

func TestInAppNoticesMatchNoticeFile(t *testing.T) {
	notice, err := os.ReadFile(noticePath)
	if err != nil {
		t.Fatalf("read NOTICE: %v", err)
	}

	want := renderDoc(string(notice))

	if *update {
		if err := os.MkdirAll(filepath.Dir(docPath), 0o755); err != nil {
			t.Fatalf("create doc dir: %v", err)
		}
		if err := os.WriteFile(docPath, []byte(want), 0o644); err != nil {
			t.Fatalf("write doc: %v", err)
		}
		t.Logf("regenerated %s", docPath)
		return
	}

	got, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read %s: %v", docPath, err)
	}

	if string(got) != want {
		t.Errorf("%s is out of sync with NOTICE.\nRegenerate it with:\n\tcd desktop && go test -run TestInAppNoticesMatchNoticeFile -update", docPath)
	}
}

// A NOTICE that has gone stale is worse than none, since it claims to be a
// complete list. These are the components whose absence would mean someone
// added or removed a dependency without touching NOTICE.
func TestNoticeCoversRedistributedComponents(t *testing.T) {
	notice, err := os.ReadFile(noticePath)
	if err != nil {
		t.Fatalf("read NOTICE: %v", err)
	}
	text := string(notice)

	for _, component := range []string{
		// Desktop
		"Android SDK Platform-Tools",
		"Wails",
		"go-webview2",
		"go-ansi-parser",
		"slicer",
		"pkg/errors",
		"uniseg",
		"golang.org/x/sys",
		"Go standard library",
		"Svelte",
		"marked",
		// Android
		"Kotlin Standard Library",
	} {
		if !strings.Contains(text, component) {
			t.Errorf("NOTICE is missing an entry for %q", component)
		}
	}

	for _, license := range []string{
		"The MIT License",
		"The BSD 2-Clause License",
		"The BSD 3-Clause License",
		"Apache License",
	} {
		if !strings.Contains(text, license) {
			t.Errorf("NOTICE is missing the full text of %q", license)
		}
	}
}
