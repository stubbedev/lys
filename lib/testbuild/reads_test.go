package testbuild

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestReadCallsAreThoseOfTheFunctionOnItsOwnThread(t *testing.T) {
	zero, err := os.Open("/dev/zero")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zero.Close() }()
	read := func(times int) {
		var b [1]byte
		for range times {
			if _, err := unix.Read(int(zero.Fd()), b[:]); err != nil {
				t.Error(err)
			}
		}
	}
	for _, times := range []int{0, 1, 5} {
		if got := ReadCalls(t, func() { read(times) }); got != uint64(times) {
			t.Errorf("%d reads counted as %d", times, got)
		}
	}
	if got := ReadCalls(t, func() {
		done := make(chan struct{})
		go func() { defer close(done); read(3) }()
		<-done
	}); got != 0 {
		t.Errorf("%d reads counted of another goroutine's, want none", got)
	}
}
