package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullSampleWithoutGitIsActionableAndCreatesNothing(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	outDir := filepath.Join(root, "must-not-exist")
	var out, errw bytes.Buffer
	if got := run([]string{"sample", "--out", outDir, "--year", "2026"}, &out, &errw); got != 1 {
		t.Fatalf("exit=%d", got)
	}
	for _, text := range []string{"Git is required", "Install Git", "PATH", "retry", "yearbook demo", "without Git"} {
		if !strings.Contains(errw.String(), text) {
			t.Fatalf("missing %q in %s", text, errw.String())
		}
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("output created: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected success output %s", out.String())
	}
	// The suggested alternative is functional with the same absent Git PATH.
	_, state, err := prepareDemo(root, 2026)
	if err != nil {
		t.Fatal(err)
	}
	st, err := loadState(state)
	if err != nil {
		t.Fatal(err)
	}
	p, a, _, h := st.counts()
	if p != 3 || a != 0 || h != 1 || !st.DemoSample {
		t.Fatalf("demo %d private %d approved %d held", p, a, h)
	}
}
