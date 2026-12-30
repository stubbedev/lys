package ptytest

import (
	"io"
	"testing"

	"golang.org/x/sys/unix"
)

func TestBothEndsAreOneTerminal(t *testing.T) {
	person, program := Open(t, unix.Winsize{Col: 132, Row: 40})
	size, err := unix.IoctlGetWinsize(int(program.Fd()), unix.TIOCGWINSZ)
	if err != nil || size.Col != 132 || size.Row != 40 {
		t.Errorf("the size is %+v, %v", size, err)
	}
	if _, err := person.WriteString("typed\n"); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len("typed\n"))
	if _, err := io.ReadFull(program, got); err != nil || string(got) != "typed\n" {
		t.Errorf("the program reads %q, %v", got, err)
	}
}
