// Package ptytest gives a test a terminal to run a program on.
package ptytest

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/pty"
)

// Open are both ends of a pseudo-terminal of a size: what a person has
// before them, and what the program under test runs on. Both close with the test.
func Open(t testing.TB, size unix.Winsize) (person, program *os.File) {
	t.Helper()
	both, err := pty.Open(pty.Device)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = both.Close() })
	if err := pty.Resize(both.Person, size); err != nil {
		t.Fatal(err)
	}
	return both.Person, both.Program
}
