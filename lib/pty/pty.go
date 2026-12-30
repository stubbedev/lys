// Package pty opens pseudo-terminals.
package pty

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/vtconsole"
)

// Device is what a pseudo-terminal is opened from.
const Device = "/dev/ptmx"

// Terminal is both ends of a pseudo-terminal: what a person has before them,
// whose reads and writes a deadline or its close ends, and what a program runs
// on.
type Terminal struct {
	Person, Program *os.File
}

// Open is a new pseudo-terminal of device, a Device.
func Open(device string) (*Terminal, error) {
	fd, err := unix.Open(device, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("pty: open %s: %w", device, err)
	}
	t := &Terminal{Person: os.NewFile(uintptr(fd), device)}
	err = control(t.Person, func(fd int) error {
		if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
			return fmt.Errorf("unlock: %w", err)
		}
		peer, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCGPTPEER, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC)
		if errno != 0 {
			return errno
		}
		t.Program = os.NewFile(peer, device+" peer")
		return nil
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("pty: open the peer of %s: %w", device, err), t.Person.Close())
	}
	return t, nil
}

// Close closes both ends.
func (t *Terminal) Close() error { return errors.Join(t.Program.Close(), t.Person.Close()) }

// Resize gives the terminal of f, one of its ends, a size.
func Resize(f *os.File, size unix.Winsize) error {
	err := control(f, func(fd int) error { return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size) })
	if err != nil {
		return fmt.Errorf("pty: resize %s: %w", f.Name(), err)
	}
	return nil
}

// Input is how a terminal treats what is typed into it.
type Input struct {
	// Echoes is that it shows it.
	Echoes bool
	// Lines is that a program gets it line by line. A program that edits its
	// line itself gets each key.
	Lines bool
}

// InputOf is how the terminal of f, one of its ends, treats what is typed now.
func InputOf(f *os.File) (in Input, err error) {
	err = control(f, func(fd int) error {
		state, err := unix.IoctlGetTermios(fd, unix.TCGETS)
		if err != nil {
			return err
		}
		in = Input{Echoes: state.Lflag&unix.ECHO != 0, Lines: state.Lflag&unix.ICANON != 0}
		return nil
	})
	if err != nil {
		return Input{}, fmt.Errorf("pty: read the state of %s: %w", f.Name(), err)
	}
	return in, nil
}

func control(f *os.File, do func(fd int) error) error {
	return vtconsole.Terminal{File: f}.Control(do)
}
