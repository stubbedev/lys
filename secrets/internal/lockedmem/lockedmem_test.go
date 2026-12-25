package lockedmem

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/memory-go"
	"golang.org/x/sys/unix"
)

func TestAFailedMlockIsLoggedOnceWithItsContext(t *testing.T) {
	var logged []string
	g := Memory{
		mlock: func(*memory.Secret) error { return unix.ENOMEM },
		limit: func() (uint64, error) { return 65536, nil },
		logf:  func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) },
	}
	for range 2 {
		b, err := g.New(4096)
		if err != nil {
			t.Fatal(err)
		}
		b.Destroy()
	}
	if len(logged) != 1 {
		t.Fatalf("logged %q, want one line", logged)
	}
	for _, want := range []string{"swap", unix.ENOMEM.Error(), "RLIMIT_MEMLOCK 65536 bytes", "LimitMEMLOCK="} {
		if !strings.Contains(logged[0], want) {
			t.Errorf("%q does not say %q", logged[0], want)
		}
	}
}

func TestAFailedMlockStillLogsWithoutTheLimit(t *testing.T) {
	var logged []string
	g := Memory{
		mlock: func(*memory.Secret) error { return unix.EPERM },
		limit: func() (uint64, error) { return 0, errors.New("no limit") },
		logf:  func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) },
	}
	b, err := g.New(4096)
	if err != nil {
		t.Fatal(err)
	}
	b.Destroy()
	if len(logged) != 1 || !strings.Contains(logged[0], "RLIMIT_MEMLOCK unknown") {
		t.Errorf("logged %q", logged)
	}
}

func TestASuccessfulMlockLogsNothing(t *testing.T) {
	g := Memory{
		mlock: func(*memory.Secret) error { return nil },
		limit: func() (uint64, error) { return 0, nil },
		logf:  func(string, ...any) { t.Error("logged after a successful mlock") },
	}
	b, err := g.New(4096)
	if err != nil {
		t.Fatal(err)
	}
	b.Destroy()
}

func TestABufHoldsItsBytesUntilDestroyed(t *testing.T) {
	b, err := NewMemory(t.Logf).Copy([]byte("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b.Bytes()) != "hunter2" || len(b.Bytes()) != 7 || cap(b.Bytes()) != 7 {
		t.Fatalf("Bytes = %q (cap %d)", b.Bytes(), cap(b.Bytes()))
	}
	if !b.Holds(b.Bytes()) || !b.Holds(b.Bytes()[2:4]) {
		t.Error("the buffer does not hold its own bytes")
	}
	if b.Holds([]byte("hunter2")) || b.Holds(nil) {
		t.Error("the buffer holds a heap slice")
	}
	view := b.Bytes()[:1]
	b.Destroy()
	if !b.Destroyed() || b.Bytes() != nil || b.Holds(view) {
		t.Error("a destroyed buffer still holds memory")
	}
	b.Destroy()
	if _, err := NewMemory(t.Logf).New(0); err == nil {
		t.Error("a zero-length buffer was mapped")
	}
}

func TestAnUnlockedBufIsZeroedAndReleasedLikeALockedOne(t *testing.T) {
	b, err := NewUnlocked(3 * 4096)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Bytes(); len(got) != 3*4096 || bytes.ContainsFunc(got, func(r rune) bool { return r != 0 }) {
		t.Fatalf("%d bytes, want %d zeroed", len(got), 3*4096)
	}
	b.Destroy()
	if !b.Destroyed() || b.Bytes() != nil {
		t.Error("a destroyed buffer still holds memory")
	}
	if _, err := NewUnlocked(0); err == nil {
		t.Error("a zero-length buffer was mapped")
	}
}
