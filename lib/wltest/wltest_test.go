package wltest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// verdict is a test that records how it ended.
type verdict struct {
	testing.TB
	skipped, failed string
}

type ended struct{}

func (v *verdict) Helper() {}

func (v *verdict) Skipf(format string, args ...any) {
	v.skipped = fmt.Sprintf(format, args...)
	panic(ended{})
}

func (v *verdict) Fatalf(format string, args ...any) {
	v.failed = fmt.Sprintf(format, args...)
	panic(ended{})
}

func verdictOf(t *testing.T, run func(t testing.TB)) (v *verdict) {
	t.Helper()
	v = &verdict{TB: t}
	defer func() {
		if r := recover(); r != nil && r != any(ended{}) {
			panic(r)
		}
	}()
	run(v)
	return v
}

func TestACompositorStartsOnlyWhereTheRunLetsIt(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "there"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for name, c := range map[string]struct {
		let, program    string
		skipped, failed string
		path            string
	}{
		"let":                      {let: "1", program: "there", path: filepath.Join(bin, "there")},
		"let without the program":  {let: "1", program: "gone", failed: "gone is not installed"},
		"not let":                  {program: "there", skipped: HeadlessEnv + " is not set"},
		"not let, and not present": {program: "gone", skipped: HeadlessEnv + " is not set"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(HeadlessEnv, c.let)
			var path string
			v := verdictOf(t, func(t testing.TB) { path = Compositor(t, c.program) })
			if path != c.path || (v.skipped != "") != (c.skipped != "") || !strings.Contains(v.skipped, c.skipped) || (v.failed != "") != (c.failed != "") || !strings.Contains(v.failed, c.failed) {
				t.Errorf("path %q, skipped %q, failed %q; want %q, %q, %q", path, v.skipped, v.failed, c.path, c.skipped, c.failed)
			}
		})
	}
}

func TestABootedSessionIsJoinedOnlyWhereARecipeNamesIt(t *testing.T) {
	t.Setenv(HeadlessEnv, "1")
	t.Setenv(SessionEnv, "")
	if v := verdictOf(t, Require); !strings.Contains(v.skipped, SessionEnv) {
		t.Errorf("without a session: skipped %q, want %s named", v.skipped, SessionEnv)
	}
	t.Setenv(SessionEnv, t.TempDir())
	if v := verdictOf(t, Require); v.skipped != "" {
		t.Errorf("with a session: skipped %q", v.skipped)
	}
}
