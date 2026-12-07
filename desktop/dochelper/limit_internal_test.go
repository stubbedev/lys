package dochelper

import (
	"os"
	"runtime/debug"
	"testing"

	"golang.org/x/sys/unix"
)

// processLimits are the limits Limit sets on the calling process: the
// data it may map and the memory the collector works to stay within.
type processLimits struct {
	data unix.Rlimit
	soft int64
}

func currentLimits(t *testing.T) processLimits {
	t.Helper()
	var l processLimits
	if err := unix.Getrlimit(unix.RLIMIT_DATA, &l.data); err != nil {
		t.Fatalf("reading RLIMIT_DATA: %v", err)
	}
	l.soft = debug.SetMemoryLimit(-1)
	return l
}

func testExecutable(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}
