package testbuild

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/kernfs"
)

// ReadCalls is how many read system calls f makes on the calling
// goroutine's thread, which the kernel counts for each thread apart, so
// what other goroutines read meanwhile is left out.
func ReadCalls(t testing.TB, f func()) uint64 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return readCalls(t, f) - readCalls(t, func() {})
}

// readCalls is ReadCalls and the calls that read the count.
func readCalls(t testing.TB, f func()) uint64 {
	t.Helper()
	before := threadReads(t)
	f()
	return threadReads(t) - before
}

func threadReads(t testing.TB) uint64 {
	t.Helper()
	const name = kernfs.ThreadIO
	io, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("testbuild: %v", err)
	}
	for line := range strings.Lines(string(io)) {
		count, ok := strings.CutPrefix(line, "syscr: ")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(count), 10, 64)
		if err != nil {
			t.Fatalf("testbuild: the read calls in %s: %v", name, err)
		}
		return n
	}
	t.Fatalf("testbuild: no syscr in %s: %q", name, io)
	return 0
}
