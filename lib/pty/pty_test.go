package pty

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func open(t *testing.T) *Terminal {
	t.Helper()
	both, err := Open(Device)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := both.Close(); err != nil {
			t.Error(err)
		}
	})
	return both
}

func TestWhatIsTypedReachesTheProgram(t *testing.T) {
	t.Parallel()
	both := open(t)
	if _, err := io.WriteString(both.Person, "typed\r"); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 16)
	if n, err := both.Program.Read(line); err != nil || string(line[:n]) != "typed\n" {
		t.Errorf("the program read %q, %v", line[:n], err)
	}
}

func TestResize(t *testing.T) {
	t.Parallel()
	both := open(t)
	want := unix.Winsize{Col: 120, Row: 40}
	if err := Resize(both.Person, want); err != nil {
		t.Fatal(err)
	}
	var got *unix.Winsize
	if err := control(both.Program, func(fd int) (err error) {
		got, err = unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
		return err
	}); err != nil || *got != want {
		t.Errorf("the program sees %v, %v", got, err)
	}
}

func TestInputFollowsTheProgram(t *testing.T) {
	t.Parallel()
	both := open(t)
	for _, want := range []Input{{Echoes: true, Lines: true}, {Lines: true}, {}, {Echoes: true}, {Echoes: true, Lines: true}} {
		if err := control(both.Program, func(fd int) error {
			state, err := unix.IoctlGetTermios(fd, unix.TCGETS)
			if err != nil {
				return err
			}
			state.Lflag &^= unix.ECHO | unix.ICANON
			if want.Echoes {
				state.Lflag |= unix.ECHO
			}
			if want.Lines {
				state.Lflag |= unix.ICANON
			}
			return unix.IoctlSetTermios(fd, unix.TCSETS, state)
		}); err != nil {
			t.Fatal(err)
		}
		if in, err := InputOf(both.Person); err != nil || in != want {
			t.Errorf("it treats input as %+v, %v, want %+v", in, err, want)
		}
	}
}

func TestWhatIsNoTerminal(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if both, err := Open(path); err == nil {
		t.Errorf("a file opens as %v", both)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := InputOf(f); err == nil {
		t.Error("a file treats input as a terminal does")
	}
	if err := Resize(f, unix.Winsize{}); err == nil {
		t.Error("a file has a size in rows")
	}
}
